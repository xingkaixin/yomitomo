package host

import (
	"runtime"
	"strings"

	"github.com/egoist/mygo"
)

func (h *Host) InstallAppMenu() {
	mygo.App.SetMenu(h.appMenu(mygo.App.Locale(), mygo.App.IsPackaged()))
}

func nativeLabels(locale string) func(zh, ja, en string) string {
	locale = strings.ToLower(locale)
	return func(zh, ja, en string) string {
		switch {
		case strings.HasPrefix(locale, "zh"):
			return zh
		case strings.HasPrefix(locale, "ja"):
			return ja
		default:
			return en
		}
	}
}

func (h *Host) appMenu(locale string, packaged bool) *mygo.Menu {
	label := nativeLabels(locale)
	command := func(name, command, accelerator string) *mygo.MenuItem {
		return &mygo.MenuItem{Label: name, Accelerator: accelerator, Click: func(*mygo.MenuItem, *mygo.Window) { h.emitMain(evAppMenuCommand, command) }}
	}
	link := func(name, url string) *mygo.MenuItem {
		return &mygo.MenuItem{Label: name, Click: func(*mygo.MenuItem, *mygo.Window) { _ = mygo.Shell.OpenExternal(url) }}
	}
	var menus []*mygo.MenuItem
	if runtime.GOOS == "darwin" {
		menus = append(menus, &mygo.MenuItem{Label: "Yomitomo", Submenu: []*mygo.MenuItem{
			command(label("关于 Yomitomo", "Yomitomo について", "About Yomitomo"), "open-about", ""), mygo.Separator(),
			command(label("设置...", "設定...", "Settings..."), "open-settings", "CmdOrCtrl+,"), mygo.Separator(),
			{Role: mygo.RoleHide}, {Role: mygo.RoleHideOthers}, {Role: mygo.RoleUnhide}, mygo.Separator(), {Role: mygo.RoleQuit},
		}})
	}
	exit := &mygo.MenuItem{Role: mygo.RoleQuit, Label: label("退出", "終了", "Exit")}
	if runtime.GOOS == "darwin" {
		exit = &mygo.MenuItem{Role: mygo.RoleClose}
	}
	file := &mygo.MenuItem{Label: label("文件", "ファイル", "File"), Submenu: []*mygo.MenuItem{
		command(label("快速搜索…", "クイック検索…", "Quick Search…"), "quick-search", "CmdOrCtrl+K"), mygo.Separator(),
		command(label("导入网页文章...", "Web 記事を追加...", "New Web Article..."), "import-web", "CmdOrCtrl+N"),
		command(label("导入电子书...", "電子書籍を読み込む...", "Import Ebook..."), "import-ebook", "CmdOrCtrl+Shift+N"),
		command(label("导入 PDF...", "PDF を読み込む...", "Import PDF..."), "import-pdf", "CmdOrCtrl+Alt+N"),
		command(label("导入文本...", "テキストを読み込む...", "Import Text..."), "import-text", ""), mygo.Separator(),
		command(label("同步微信读书", "WeRead を同期", "Sync WeRead"), "sync-weread", ""), mygo.Separator(),
		command(label("备份数据库...", "データベースをバックアップ...", "Back Up Database..."), "backup-database", ""),
		command(label("恢复数据库...", "データベースを復元...", "Restore Database..."), "restore-database", ""), mygo.Separator(), exit,
	}}
	edit := &mygo.MenuItem{Label: label("编辑", "編集", "Edit"), Role: mygo.RoleEditMenu}
	view := &mygo.MenuItem{Label: label("显示", "表示", "View")}
	if !packaged {
		view.Submenu = []*mygo.MenuItem{
			{Role: mygo.RoleReload, Label: label("重新载入", "再読み込み", "Reload")},
			{Role: mygo.RoleForceReload, Label: label("强制重新载入", "強制再読み込み", "Force Reload")},
			{Role: mygo.RoleToggleDevTools, Label: label("切换开发者工具", "開発者ツールを切り替える", "Toggle Developer Tools")},
			mygo.Separator(),
		}
	}
	view.Submenu = append(view.Submenu, &mygo.MenuItem{Label: label("缩放", "拡大／縮小", "Zoom"), Submenu: []*mygo.MenuItem{
		{Role: mygo.RoleResetZoom, Label: label("实际大小", "実際のサイズ", "Actual Size")},
		{Role: mygo.RoleZoomIn, Label: label("放大", "拡大", "Zoom In")},
		{Role: mygo.RoleZoomOut, Label: label("缩小", "縮小", "Zoom Out")},
	}}, mygo.Separator(), &mygo.MenuItem{Role: mygo.RoleToggleFullScreen, Label: label("进入/退出全屏", "フルスクリーンを切り替える", "Enter / Exit Full Screen")})
	menus = append(menus, file, edit, view)
	if runtime.GOOS == "darwin" {
		menus = append(menus, &mygo.MenuItem{Label: label("窗口", "ウィンドウ", "Window"), Submenu: []*mygo.MenuItem{
			{Label: label("最小化", "しまう", "Minimize"), Accelerator: "CmdOrCtrl+M", Click: func(_ *mygo.MenuItem, w *mygo.Window) {
				if w == nil {
					return
				}
				h.mu.Lock()
				dock := h.nativeMinimize[w]
				h.mu.Unlock()
				if dock != nil {
					dock()
					return
				}
				if entry := h.findDiscussionWindow(w); entry != nil {
					go h.transitionDiscussionWindow(entry, "minimize")
					return
				}
				w.Minimize()
			}},
			{Role: mygo.RoleZoom, Label: label("缩放", "拡大／縮小", "Zoom")}, mygo.Separator(), {Role: mygo.RoleFront},
		}})
	}
	home := "https://yomitomo.app" + label("", "/ja", "/en")
	menus = append(menus, &mygo.MenuItem{Label: label("帮助", "ヘルプ", "Help"), Submenu: []*mygo.MenuItem{
		link(label("帮助文档", "Yomitomo ヘルプ", "Yomitomo Help"), home+"/docs/?utm_source=desktop-app"),
		link(label("更新日志", "更新履歴", "Release Notes"), home+"/changelogs/?utm_source=desktop-app"),
		link(label("反馈问题", "問題を報告", "Report Issue"), "https://github.com/xingkaixin/yomitomo/issues"),
		mygo.Separator(), command(label("检查更新...", "アップデートを確認...", "Check for Updates..."), "check-updates", ""),
	}})
	return mygo.NewMenu(menus)
}
