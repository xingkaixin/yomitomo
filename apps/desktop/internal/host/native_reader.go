package host

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/url"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/assistant"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/native"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/reader"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

// OpenNativeReader starts directly in an article. The library creates
// its WebView only on Back, so reading can be tested independently of WebKit.
func (h *Host) OpenNativeReader(ctx context.Context, files fs.FS, id string) error {
	settings, err := h.store.ReadSettings(ctx)
	if err != nil {
		return err
	}
	if settings.AppLockEnabled {
		return errors.New("app lock requires the full desktop")
	}
	if id == "latest" {
		items, err := h.store.ListAllArticleSummaries(ctx)
		if err != nil {
			return err
		}
		for _, item := range items {
			if reader.IsPlainText(item.SourceType, item.Text) {
				id = item.ID
				break
			}
		}
	}
	article, err := h.store.GetArticle(ctx, id)
	if err != nil {
		return err
	}
	if article == nil {
		return reader.ErrUnsupported
	}
	resources, err := reader.Load(files)
	if err != nil {
		return err
	}

	var win *mygo.Window
	view, err := h.nativeArticle(ctx, resources, article, func() {
		if err := h.AttachMainWindow(win); err != nil {
			log.Printf("open library: %v", err)
			return
		}
		h.InstallAppMenu()
	})
	if err != nil {
		return err
	}
	opts := h.WindowOptions()
	opts.Content = ui.View(func() {
		ui.Dynamic(func() {
			if h.mainViewSig.Get() == nil {
				view.Show()
				return
			}
			h.MainWindowView()
		})
	})
	win = mygo.NewWindow(opts)
	h.setMainWindow(win)
	win.Show()
	return nil
}

// Use the same command handlers and application lock as the renderer.
func (h *Host) invokeNative(ctx context.Context, channel string, input ...any) (any, error) {
	if (channel == "pdf:import-file" || channel == "ebook:import-file") && len(input) == 1 {
		if payload, ok := input[0].(map[string]any); ok {
			if raw, hasBytes := payload["data"].([]byte); hasBytes {
				if !h.maintenance.TryRLock() {
					return nil, fmt.Errorf("DATA_MANAGEMENT_DATABASE_REPLACING")
				}
				defer h.maintenance.RUnlock()
				if err := h.assertAppLockUnlocked(ctx, channel); err != nil {
					return nil, err
				}
				fileName, _ := payload["fileName"].(string)
				if channel == "ebook:import-file" {
					return h.importEbookBytes(ctx, fileName, raw)
				}
				return h.importPDFBytes(ctx, fileName, raw)
			}
		}
	}
	args := make([]json.RawMessage, len(input))
	for i, value := range input {
		data, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		args[i] = data
	}
	return h.dispatch(ctx, channel, args)
}

type readerAppearance struct {
	reader.Preferences
	Backgrounds map[string]string `json:"backgrounds"`
}

func (h *Host) appearancePath() string {
	return filepath.Join(h.store.UserDataDir(), "reader-preferences.json")
}

func (h *Host) saveAppearance(appearance readerAppearance) error {
	raw, err := json.Marshal(appearance)
	if err != nil {
		return err
	}
	return os.WriteFile(h.appearancePath(), raw, 0600)
}

func (d *DesktopIPC) NativeReaderAppearance(ctx context.Context) *readerAppearance {
	if d.host.assertAppLockUnlocked(ctx, "reader:appearance") != nil {
		return nil
	}
	var saved readerAppearance
	if raw, err := os.ReadFile(d.host.appearancePath()); err == nil && json.Unmarshal(raw, &saved) == nil {
		return &saved
	}
	return nil
}

type distillationDraft struct {
	Content *string `json:"content"`
}

func draftKey(articleID, annotationID string) string {
	return "annotation-distillation-draft:" + articleID + ":" + annotationID
}

func (h *Host) draftPath(articleID, annotationID string) string {
	name := fmt.Sprintf("%x.json", sha256.Sum256([]byte(draftKey(articleID, annotationID))))
	return filepath.Join(h.store.UserDataDir(), "distillation-drafts", name)
}

func (h *Host) readDraft(articleID, annotationID string) (*distillationDraft, error) {
	raw, err := os.ReadFile(h.draftPath(articleID, annotationID))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var draft distillationDraft
	if err := json.Unmarshal(raw, &draft.Content); err != nil {
		return nil, err
	}
	return &draft, nil
}

func (h *Host) saveDraft(articleID, annotationID string, draft *string) error {
	path := h.draftPath(articleID, annotationID)
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	// JSON null supersedes a migrated Electron draft. An empty string is an intentional edit.
	tmp, err := os.CreateTemp(dir, ".draft-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	err = json.NewEncoder(tmp).Encode(draft)
	if closeErr := tmp.Close(); err != nil {
		return err
	} else if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), path)
}

func (h *Host) nativeArticle(ctx context.Context, resources *reader.Resources, article *store.ArticleRecord, back func()) (*reader.View, error) {
	shell, err := h.store.ReadShellStore(ctx)
	if err != nil {
		return nil, err
	}
	id, settings := article.ID, shell.Settings
	var sourcePath func(string) (string, error)
	if article.SourceType == "ebook" {
		sourcePath = h.store.ResolveEbookPath
	} else if article.SourceType == "pdf" {
		sourcePath = h.store.ResolvePDFPath
	}
	storage, _ := h.IPC().ElectronReaderStorage(ctx)
	var preferences reader.Preferences
	preferences.PDFEyeCare = storage["yomitomo.desktop.pdfEyeCareMode"] == "1"
	var backgrounds map[string]string
	_ = json.Unmarshal([]byte(storage["yomitomo.desktop.readerSettings"]), &preferences)
	_ = json.Unmarshal([]byte(storage["yomitomo.desktop.readerBackgroundsByTone"]), &backgrounds)

	if saved := h.IPC().NativeReaderAppearance(ctx); saved != nil {
		preferences = saved.Preferences
		if saved.Backgrounds != nil {
			backgrounds = saved.Backgrounds
		}
	}
	dark := settings.ThemeID == "dark" || settings.ThemeID == "system" && mygo.Theme.IsDark()
	if backgrounds == nil {
		backgrounds = map[string]string{}
	}
	save := func(prefs reader.Preferences) error {
		if h.store.ReadOnly() {
			return nil
		}
		return h.saveAppearance(readerAppearance{prefs, backgrounds})
	}
	return reader.New(resources, reader.Options{
		Article: article, User: shell.User, Settings: settings, Agents: shell.Agents, Back: back, Invoke: h.invokeNative,
		ResolveSource: sourcePath, SavePreferences: save, NewAnnotationWindow: h.newNativeAnnotationWindow,
		LoadDraft: func(annotationID string) (*string, error) {
			draft, err := h.readDraft(id, annotationID)
			if err != nil {
				return nil, err
			}
			if draft != nil {
				return draft.Content, nil
			}
			if value, ok := storage[draftKey(id, annotationID)]; ok {
				return &value, nil
			}
			return nil, nil
		},
		SaveDraft: func(annotationID string, draft *string) error {
			return h.saveDraft(id, annotationID, draft)
		},
		Review: func(ctx context.Context, payload json.RawMessage, emit func(map[string]any)) {
			if err := h.assertAppLockUnlocked(ctx, "assistant:distillation-review"); err != nil {
				emit(map[string]any{"type": "error", "message": err.Error()})
				return
			}
			h.assistant.RunDistillationReview(ctx, payload, emit)
		},
		WatchRuns: func(receive func(assistant.RunEvent)) func() {
			h.mu.Lock()
			h.nativeRun = receive
			h.mu.Unlock()
			for _, event := range h.assistant.ListActiveRuns(id) {
				receive(event)
			}
			return func() { h.mu.Lock(); h.nativeRun = nil; h.mu.Unlock() }
		},
		WatchTranslation: func(receive func(string)) func() {
			h.mu.Lock()
			h.nativeTranslation = func(articleID, sourceID string) {
				if id == articleID {
					receive(sourceID)
				}
			}
			h.mu.Unlock()
			return func() { h.mu.Lock(); h.nativeTranslation = nil; h.mu.Unlock() }
		},
		Preferences: preferences, Backgrounds: backgrounds,
		Dark: dark,
		SaveAnnotation: func(record store.AnnotationRecord) error {
			patch, err := h.saveAnnotation(ctx, id, record)
			if err == nil && patch == nil {
				return errors.New("article not found")
			}
			return err
		},
		SaveProgress: func(progress map[string]any) error {
			if h.store.ReadOnly() {
				return nil
			}
			progress["updatedAt"] = store.NowISO()
			raw, err := json.Marshal(progress)
			if err != nil {
				return err
			}
			_, err = h.saveReadingProgress(ctx, id, raw)
			return err
		},
	})
}

func (h *Host) newNativeAnnotationWindow(route, title string, render func(), minimize func()) *mygo.Window {
	opts := annotationWindowOptions(route, "")
	opts.Title, opts.Content = title, ui.View(render)
	win := mygo.NewWindow(opts)
	if minimize != nil {
		remove := installDiscussionMinimizeHook(win, minimize)
		h.mu.Lock()
		h.nativeMinimize[win] = minimize
		h.mu.Unlock()
		win.OnClosed(func() {
			h.mu.Lock()
			delete(h.nativeMinimize, win)
			h.mu.Unlock()
			remove()
		})
		win.OnMinimize(minimize)
	}
	return win
}

func (d *DesktopIPC) ReturnToNativeLibrary(ctx context.Context) {
	h := d.host
	h.mu.Lock()
	back, mv := h.nativeBack, h.mainView
	h.mu.Unlock()
	if back == nil || mv == nil || mv.Page() != mygo.CallerPage(ctx) || h.assertAppLockUnlocked(ctx, "reader:appearance") != nil {
		return
	}
	back(mv.Page())
}

func (h *Host) OpenNativeDesktop(ctx context.Context, files fs.FS) error {
	data, err := h.store.ReadShellStore(ctx)
	if err != nil {
		return err
	}
	assets, err := reader.Load(files)
	if err != nil {
		return err
	}
	var win *mygo.Window
	app := native.New(native.Options{
		Resources: assets, Store: data, Invoke: h.invokeNative,
		ReadOnly:   h.store.ReadOnly(),
		WeReadView: h.weread.ViewSignal().Get,
		Window:     func() *mygo.Window { return win },
		WatchUpdates: func(receive func(any)) func() {
			h.mu.Lock()
			h.nativeUpdate = receive
			h.mu.Unlock()
			h.updateMu.Lock()
			current := h.updateState
			h.updateMu.Unlock()
			receive(current)
			return func() {
				h.mu.Lock()
				h.nativeUpdate = nil
				h.mu.Unlock()
			}
		},
		MakeReader: func(article *store.ArticleRecord, back func()) (*reader.View, error) {
			return h.nativeArticle(ctx, assets, article, back)
		},
		UseWeb: func(id, annotation string) error {
			params := url.Values{"native-article": {id}}
			if annotation != "" {
				params.Set("native-annotation", annotation)
			}
			return h.attachMainWindow(win, "/?"+params.Encode())
		},
	})
	opts := h.WindowOptions()
	opts.Content = ui.View(func() {
		window := ui.Current()
		command := func(command string) { window.Post(func() { app.Command(command) }) }
		h.mu.Lock()
		h.nativeCommand = command
		h.nativeBack = func(page *mygo.Page) {
			window.Post(func() {
				h.mu.Lock()
				mv := h.mainView
				if mv == nil || mv.Page() != page {
					h.mu.Unlock()
					return
				}
				h.mainView, h.nativeCommand = nil, command
				h.mu.Unlock()
				h.weread.Close()
				app.ReturnToLibrary()
				h.mainViewSig.Set(nil)
				mv.Destroy()
			})
		}
		h.mu.Unlock()
		ui.Dynamic(func() {
			if h.mainViewSig.Get() != nil {
				h.MainWindowView()
				return
			}
			app.Show()
		})
	})
	win = mygo.NewWindow(opts)
	h.setMainWindow(win)
	h.startBackgroundServices()
	h.configureWeReadAutoSync()
	h.InstallAppMenu()
	win.Show()
	return nil
}
