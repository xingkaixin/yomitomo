package host

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/reader"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

// OpenNativeReader starts directly in a text article. The library creates
// its WebView only on Back, so reading can be tested independently of WebKit.
func (h *Host) OpenNativeReader(ctx context.Context, files fs.FS, id string) error {
	settings, err := h.store.ReadSettings(ctx)
	if err != nil {
		return err
	}
	if settings.AppLockEnabled || h.store.ReadOnly() {
		return errors.New("app lock and read-only profiles require the standard reader")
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
	user, err := h.store.ReadUser(ctx)
	if err != nil {
		return err
	}
	resources, err := reader.Load(files)
	if err != nil {
		return err
	}

	storage, _ := h.IPC().ElectronReaderStorage(ctx)
	var preferences reader.Preferences
	var backgrounds map[string]string
	_ = json.Unmarshal([]byte(storage["yomitomo.desktop.readerSettings"]), &preferences)
	_ = json.Unmarshal([]byte(storage["yomitomo.desktop.readerBackgroundsByTone"]), &backgrounds)
	var win *mygo.Window
	view, err := reader.New(resources, reader.Options{
		Article: article, User: user, Settings: settings,
		Preferences: preferences, Backgrounds: backgrounds,
		Dark: settings.ThemeID == "dark" || settings.ThemeID == "system" && mygo.Theme.IsDark(),
		SaveAnnotation: func(record store.AnnotationRecord) error {
			patch, err := h.saveAnnotation(ctx, id, record)
			if err == nil && patch == nil {
				return errors.New("article not found")
			}
			return err
		},
		SaveProgress: func(progress float64) error {
			raw, err := json.Marshal(map[string]any{"kind": "scroll", "progress": progress, "updatedAt": store.NowISO()})
			if err != nil {
				return err
			}
			_, err = h.saveReadingProgress(ctx, id, raw)
			return err
		},
		Back: func() {
			if err := h.AttachMainWindow(win); err != nil {
				log.Printf("open library: %v", err)
				return
			}
			h.InstallAppMenu()
		},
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
	win.Show()
	return nil
}
