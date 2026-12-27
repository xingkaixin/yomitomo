package main

import (
	"context"
	"flag"
	"io"
	"log"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/locales/ja"
	_ "github.com/egoist/mygo/locales/zh-Hans"
	"github.com/egoist/mygo/protocol"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/frontend"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/host"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/importer"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func main() {
	dbFlag := flag.String("db", "", "Explicit path to yomitomo.sqlite (writable)")
	readOnly := flag.Bool("readonly", false, "Open the Electron profile database as a safe read-only snapshot copy")
	useReal := flag.Bool("use-electron-profile", false, "Open the existing Electron profile database directly (read-write)")
	nativeApp := flag.Bool("native", true, "Use the native MyGo desktop UI")
	useWeb := flag.Bool("web", false, "Open the fallback web desktop UI instead of native")
	nativeReader := flag.String("native-reader", "", "Preview native reading (article ID or latest plain text, development only)")
	flag.Parse()

	// mygo build generates bindings before it builds the renderer or stages its resources.
	if os.Getenv("MYGO_GENERATE") != "" {
		mygo.BindAs("DesktopIPC", &host.DesktopIPC{})
		if err := mygo.App.Run(); err != nil {
			log.Fatal(err)
		}
		return
	}

	mygo.App.SetName("Yomitomo")
	mygo.App.SetVersion(host.AppVersion)
	mygo.App.SetLanguages("en", "zh-Hans", "ja")

	// Skip the single-instance lock only for isolated DB/read-only runs so parallel test profiles can coexist.
	isolatedLaunch := *dbFlag != "" || *readOnly || os.Getenv("YOMITOMO_DB_PATH") != "" || os.Getenv("YOMITOMO_USER_DATA_DIR") != ""
	if !isolatedLaunch && !mygo.App.RequestSingleInstanceLock() {
		return
	}

	profile := store.ResolveProfile(mygo.App.IsPackaged())
	if mygo.App.IsPackaged() || *useReal {
		// Align MyGo's userData path with Electron (@yomitomo/desktop) so existing
		// databases, books, PDFs, models, and sessions migrate seamlessly.
		mygo.App.SetPath(mygo.PathUserData, profile.UserDataDir)
	}
	ctx := context.Background()

	st, cleanup, err := openStore(ctx, profile, *dbFlag, *readOnly, *useReal)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	defer cleanup()
	defer st.Close()

	distFS, distPath, err := frontend.ResolveDistFS()
	if err != nil {
		log.Fatalf("resolve frontend dist: %v", err)
	}
	importer.SetPDFiumFS(distFS)
	log.Printf("[Yomitomo/MyGo] frontend=%s db=%s userData=%s readOnly=%v", distPath, st.Path(), st.UserDataDir(), st.ReadOnly())

	if err := st.LoadAgentPresets(distFS); err != nil {
		log.Fatalf("load agent presets: %v", err)
	}
	h := host.New(st, profile)
	defer h.Close()
	protocol.Handle("mygo", frontend.NewSchemeHandler(distFS, st))
	mygo.BindAs("DesktopIPC", h.IPC())

	openMainWindow := func() {
		if *nativeApp && !*useWeb {
			if err := h.OpenNativeDesktop(ctx, distFS); err == nil {
				return
			} else {
				log.Printf("[Yomitomo] native desktop unavailable, falling back to web UI: %v", err)
			}
		}
		h.InstallAppMenu()
		win := mygo.NewWindow(h.WindowOptions())
		if err := h.AttachMainWindow(win); err != nil {
			log.Fatalf("attach main window: %v", err)
		}
		win.Show()
	}

	mygo.App.OnSecondInstance(func(_ []string, _ string) {
		mygo.RunOnMain(func() {
			if !h.FocusMainWindow() {
				openMainWindow()
			}
		})
	})
	mygo.App.OnActivate(func(hasVisibleWindows bool) {
		if !hasVisibleWindows && !h.HasMainWindow() {
			openMainWindow()
			return
		}
		h.FocusMainWindow()
	})
	mygo.App.OnDidBecomeActive(func() {
		h.CheckTelemetryFocus()
	})
	mygo.App.OnQuit(func() {
		h.Close()
	})

	mygo.App.WhenReady(func() {
		if !mygo.App.IsPackaged() && len(frontend.AppIconPNG) > 0 {
			_ = mygo.App.Dock.SetIcon(frontend.AppIconPNG)
		}
		h.ApplyStartupSettings(ctx)
		if *nativeReader != "" && !mygo.App.IsPackaged() {
			if err := h.OpenNativeReader(ctx, distFS, *nativeReader); err == nil {
				return
			} else {
				log.Printf("[Yomitomo] native reader unavailable, opening desktop: %v", err)
			}
		}
		openMainWindow()
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func openStore(ctx context.Context, profile store.Profile, explicitDB string, readOnlyCopy, useReal bool) (*store.Store, func(), error) {
	noop := func() {}
	if explicitDB != "" {
		st, err := store.Open(ctx, explicitDB, filepath.Dir(explicitDB), false)
		return st, noop, err
	}
	if envDB := os.Getenv("YOMITOMO_DB_PATH"); envDB != "" {
		st, err := store.Open(ctx, envDB, filepath.Dir(envDB), false)
		return st, noop, err
	}
	if useReal || mygo.App.IsPackaged() {
		dbPath := filepath.Join(profile.UserDataDir, store.DBFileName)
		st, err := store.Open(ctx, dbPath, profile.UserDataDir, false)
		return st, noop, err
	}
	if readOnlyCopy {
		src := filepath.Join(profile.UserDataDir, store.DBFileName)
		if _, err := os.Stat(src); err == nil {
			tmpDir, err := os.MkdirTemp("", "yomitomo-mygo-ro-*")
			if err != nil {
				return nil, noop, err
			}
			dst := filepath.Join(tmpDir, store.DBFileName)
			for _, suffix := range []string{"", "-wal", "-shm"} {
				if _, err := os.Stat(src + suffix); err == nil {
					if err := copyFile(src+suffix, dst+suffix); err != nil {
						_ = os.RemoveAll(tmpDir)
						return nil, noop, err
					}
				}
			}
			st, err := store.Open(ctx, dst, profile.UserDataDir, true)
			if err != nil {
				_ = os.RemoveAll(tmpDir)
				return nil, noop, err
			}
			return st, func() { _ = os.RemoveAll(tmpDir) }, nil
		}
	}

	// Default dev mode: clone an existing Electron dev database into a writable
	// sandbox under os.TempDir while keeping userData pointing to existing books/PDFs.
	sandboxDir := filepath.Join(os.TempDir(), "yomitomo-mygo-dev-sandbox")
	if err := os.MkdirAll(sandboxDir, 0o755); err != nil {
		return nil, noop, err
	}
	dst := filepath.Join(sandboxDir, store.DBFileName)
	userData := sandboxDir
	src := filepath.Join(profile.UserDataDir, store.DBFileName)
	if _, err := os.Stat(src); err == nil {
		userData = profile.UserDataDir
		if _, err := os.Stat(dst); err != nil {
			for _, suffix := range []string{"", "-wal", "-shm"} {
				if _, err := os.Stat(src + suffix); err == nil {
					_ = copyFile(src+suffix, dst+suffix)
				}
			}
		}
	}
	st, err := store.Open(ctx, dst, userData, false)
	return st, noop, err
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}
