package host

import (
	"encoding/base64"
	"encoding/json"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

const discussionTransitionTimeout = 1000 * time.Millisecond

type discussionSnapshot struct {
	imageDataURL string
	view         json.RawMessage
	bounds       mygo.Rectangle
}

type discussionTransitionResponse struct {
	Type         string          `json:"type"`
	WindowID     int             `json:"windowId"`
	TransitionID int             `json:"transitionId"`
	View         json.RawMessage `json:"view,omitempty"`
	Prepared     bool            `json:"prepared,omitempty"`
}

type activeDiscussionTransition struct {
	id        int
	windowID  int
	direction string
	phase     string // "preparing" | "animating"
	aborted   bool

	mu      sync.Mutex
	waitFor string
	replyCh chan *discussionTransitionResponse
	doneCh  chan struct{}
}

func (t *activeDiscussionTransition) abort() {
	t.mu.Lock()
	t.aborted = true
	ch := t.replyCh
	t.replyCh = nil
	t.waitFor = ""
	t.mu.Unlock()
	if ch != nil {
		select {
		case ch <- nil:
		default:
		}
	}
}

func (t *activeDiscussionTransition) deliver(resp discussionTransitionResponse) {
	t.mu.Lock()
	if t.aborted || t.replyCh == nil || (t.waitFor != "" && resp.Type != t.waitFor) {
		t.mu.Unlock()
		return
	}
	ch := t.replyCh
	t.replyCh = nil
	t.waitFor = ""
	t.mu.Unlock()
	select {
	case ch <- &resp:
	default:
	}
}

func (t *activeDiscussionTransition) exchange(expectedType string, send func()) *discussionTransitionResponse {
	t.mu.Lock()
	if t.aborted {
		t.mu.Unlock()
		return nil
	}
	ch := make(chan *discussionTransitionResponse, 1)
	t.waitFor = expectedType
	t.replyCh = ch
	t.mu.Unlock()

	send()

	timer := time.NewTimer(discussionTransitionTimeout)
	defer timer.Stop()
	select {
	case resp := <-ch:
		return resp
	case <-timer.C:
		t.mu.Lock()
		if t.replyCh == ch {
			t.replyCh = nil
			t.waitFor = ""
		}
		t.mu.Unlock()
		return nil
	}
}

func (h *Host) handleDiscussionTransitionResponse(resp discussionTransitionResponse) {
	h.mu.Lock()
	tr := h.discTransitions[resp.WindowID]
	h.mu.Unlock()
	if tr == nil || tr.id != resp.TransitionID {
		return
	}
	tr.deliver(resp)
	if resp.Type == "finished" {
		<-tr.doneCh
	}
}

func (h *Host) cancelDiscussionTransition(windowID int) {
	h.mu.Lock()
	tr := h.discTransitions[windowID]
	h.mu.Unlock()
	if tr != nil {
		tr.abort()
	}
}

// transitionDiscussionWindow coordinates the Electron-compatible morph transition
// between a floating discussion window and its docked corner capsule in the reader.
func (h *Host) transitionDiscussionWindow(entry *annotationWindowEntry, direction string) {
	if entry == nil || entry.window == nil || entry.route != "annotation-discussion" {
		return
	}
	win := entry.window

	h.mu.Lock()
	mainWin := h.mainWin
	if cur := h.discTransitions[entry.windowID]; cur != nil {
		cur.mu.Lock()
		cur.direction = direction
		phase := cur.phase
		trID := cur.id
		cur.mu.Unlock()
		h.mu.Unlock()
		if phase == "animating" {
			h.emitMain(evAnnTransition, map[string]any{
				"type":         "animate",
				"windowId":     entry.windowID,
				"transitionId": trID,
				"direction":    direction,
			})
		}
		<-cur.doneCh
		return
	}

	alreadySettled := (direction == "minimize" && entry.minimized && !win.IsVisible()) ||
		(direction == "restore" && !entry.minimized && win.IsVisible() && !win.IsMinimized())
	if alreadySettled {
		h.mu.Unlock()
		if direction == "restore" {
			win.Show()
			win.Focus()
			h.emitDiscussionWindowState(entry, false)
		}
		return
	}

	if mainWin == nil || !mainWin.IsVisible() || mainWin.IsMinimized() {
		h.mu.Unlock()
		h.settleDiscussionWindow(entry, direction)
		return
	}

	h.nextTransitionID++
	tr := &activeDiscussionTransition{
		id:        h.nextTransitionID,
		windowID:  entry.windowID,
		direction: direction,
		phase:     "preparing",
		doneCh:    make(chan struct{}),
	}
	h.discTransitions[entry.windowID] = tr
	cached := entry.lastSnapshot
	h.mu.Unlock()

	defer func() {
		h.mu.Lock()
		if h.discTransitions[entry.windowID] == tr {
			delete(h.discTransitions, entry.windowID)
		}
		h.mu.Unlock()
		h.emitMain(evAnnTransition, map[string]any{
			"type":         "cancel",
			"windowId":     entry.windowID,
			"transitionId": tr.id,
		})
		close(tr.doneCh)
	}()

	var (
		imageDataURL string
		viewJSON     json.RawMessage
		discBounds   mygo.Rectangle
	)

	if direction == "minimize" || cached == nil {
		// Capture page PNG + layout measurements concurrently while window is visible.
		imgCh := make(chan string, 1)
		go func() {
			pngBytes, err := win.CapturePage()
			if err != nil || len(pngBytes) == 0 {
				imgCh <- ""
				return
			}
			imgCh <- "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes)
		}()

		measured := tr.exchange("measured", func() {
			if pg := win.Page(); pg != nil {
				evAnnTransition.EmitPage(pg, map[string]any{
					"type":         "measure",
					"windowId":     entry.windowID,
					"transitionId": tr.id,
				})
			}
		})
		select {
		case imageDataURL = <-imgCh:
		case <-time.After(discussionTransitionTimeout):
		}
		if measured != nil {
			viewJSON = measured.View
		}
		discBounds = win.ContentBounds()
		if imageDataURL != "" && len(viewJSON) > 0 && discBounds.Width > 0 && discBounds.Height > 0 {
			snap := &discussionSnapshot{
				imageDataURL: imageDataURL,
				view:         viewJSON,
				bounds:       discBounds,
			}
			h.mu.Lock()
			entry.lastSnapshot = snap
			h.mu.Unlock()
		}
	} else {
		imageDataURL = cached.imageDataURL
		viewJSON = cached.view
		discBounds = cached.bounds
	}

	if imageDataURL == "" || len(viewJSON) == 0 || discBounds.Width <= 0 || discBounds.Height <= 0 {
		h.settleDiscussionWindow(entry, tr.direction)
		return
	}

	// For minimize, upsert the docked capsule BEFORE prepare so React's flushSync renders
	// the exact corner target rect before measuring the morph destination.
	if direction == "minimize" {
		h.emitDiscussionWindowState(entry, true)
	}

	mainBounds := mainWin.ContentBounds()
	relBounds := map[string]any{
		"x":      discBounds.X - mainBounds.X,
		"y":      discBounds.Y - mainBounds.Y,
		"width":  discBounds.Width,
		"height": discBounds.Height,
	}

	ready := tr.exchange("ready", func() {
		h.emitMain(evAnnTransition, map[string]any{
			"type":         "prepare",
			"windowId":     entry.windowID,
			"transitionId": tr.id,
			"direction":    tr.direction,
			"expanded":     direction == "minimize",
			"image":        imageDataURL,
			"bounds":       relBounds,
			"view":         viewJSON,
		})
	})

	if ready != nil && ready.Prepared {
		tr.mu.Lock()
		tr.phase = "animating"
		dir := tr.direction
		tr.mu.Unlock()

		if dir == "minimize" {
			h.hideDiscussionWindow(entry)
		}
		_ = tr.exchange("finished", func() {
			h.emitMain(evAnnTransition, map[string]any{
				"type":         "animate",
				"windowId":     entry.windowID,
				"transitionId": tr.id,
				"direction":    dir,
			})
		})
	}

	tr.mu.Lock()
	finalDir := tr.direction
	tr.mu.Unlock()
	h.settleDiscussionWindow(entry, finalDir)
}

func (h *Host) hideDiscussionWindow(entry *annotationWindowEntry) {
	if entry == nil || entry.window == nil {
		return
	}
	win := entry.window
	if win.IsMinimized() {
		win.Restore()
	}
	h.mu.Lock()
	entry.minimized = true
	h.mu.Unlock()
	win.Hide()
}

func (h *Host) settleDiscussionWindow(entry *annotationWindowEntry, direction string) {
	if entry == nil || entry.window == nil {
		return
	}
	if direction == "minimize" {
		h.hideDiscussionWindow(entry)
		h.emitDiscussionWindowState(entry, true)
		return
	}
	win := entry.window
	if win.IsMinimized() {
		win.Restore()
	}
	h.mu.Lock()
	entry.minimized = false
	h.mu.Unlock()
	win.Show()
	win.Focus()
	h.emitDiscussionWindowState(entry, false)
}

func (h *Host) emitDiscussionWindowState(entry *annotationWindowEntry, minimized bool) {
	if entry == nil || entry.route != "annotation-discussion" {
		return
	}
	h.emitMain(evAnnWindowState, map[string]any{
		"type": "upsert",
		"window": map[string]any{
			"articleId":    entry.articleID,
			"annotationId": entry.annotationID,
			"windowId":     entry.windowID,
			"minimized":    minimized,
		},
	})
}
