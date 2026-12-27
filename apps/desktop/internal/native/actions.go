package native

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func (a *App) bookActions(e store.LibraryCatalogEntity, hover *ui.Signal[bool]) {
	id := ref(e)
	open := ui.NewSignal(false)
	b := a.iconButton("more", a.t("library.actions.more", "title", e.Title()), func() { open.Set(!open.Peek()) }).
		Style(a.raised(), s.Position(s.Absolute), s.Top(6), s.Right(10), s.Width(34), s.Height(34), s.Radius(18), s.Padding(0),
			s.Opacity(func() float32 {
				if hover.Get() || open.Get() {
					return 1
				}
				return 0
			}), s.FocusVisible(s.Opacity(1)))
	ui.Popover(b, open, func(panel ui.Element) {
		panel.Style(a.panel(), s.MinWidth(174))
		action := func(icon, key, dialog string) ui.Element {
			return a.menuItem(icon, a.t("library."+key), func() {
				open.Set(false)
				a.target = e
				a.targets = []store.ContentRef{id}
				a.dialog.Set(dialog)
			})
		}
		pin := "library.actions.pin"
		if e.Pinned {
			pin = "library.actions.unpin"
		}
		a.menuItem("pin", a.t(pin), func() { open.Set(false); a.save("library-pin:set", map[string]any{"target": id, "pinned": !e.Pinned}) })
		switch id.Kind {
		case "collection":
			action("edit", "collection.rename", "rename")
			a.menuItem("add", a.t("library.collection.addMembers"), func() { open.Set(false); a.target = e; a.dialog.Set("add-members") })
			action("remove", "collection.delete", "delete-collection").Style(s.TextColor(a.theme.Danger.Color))
		default:
			if e.Weread != nil {
				a.menuItem("weread", a.t("library.actions.openWeReadExternal"), func() {
					open.Set(false)
					a.openWeRead(id.ID, "source", "")
				})
			}
			action("collection", "collection.addToCollection", "move")
			if col := a.catalog.Peek().Collection; col != "" {
				a.menuItem("back", a.t("library.collection.removeMember"), func() {
					open.Set(false)
					a.save("library-collection:remove-member", map[string]any{"collectionId": col, "member": id})
				})
			}
			if e.Article != nil {
				action("edit", "editMetadata.menuAction", "edit")
				action("remove", "actions.deleteArticle", "delete").Label(a.t("library.actions.deleteArticleAria", "title", e.Title())).Style(s.TextColor(a.theme.Danger.Color))
			}
		}
	}, ui.Placement{Align: s.End})
}

func (a *App) bulkBar(items []store.LibraryCatalogEntity) {
	selected := a.selection.Get()
	var local, members, unpinned []store.ContentRef
	page := map[store.ContentRef]bool{}
	for _, e := range items {
		if e.Collection != nil {
			continue
		}
		id := ref(e)
		page[id] = true
		if !selected[id] {
			continue
		}
		members = append(members, id)
		if !e.Pinned {
			unpinned = append(unpinned, id)
		}
		if id.Kind == "article" {
			local = append(local, id)
		}
	}
	if len(members) == 0 {
		return
	}
	t := a.theme
	command := func(icon, key string, run func()) ui.Element {
		label := a.t(key)
		return ui.ButtonBase().Label(label).Style(a.flat(), s.FontSize(13), s.FontWeight(s.Medium), s.Gap(6), s.TextColor(t.Ink.Color)).OnClick(run).Children(func() {
			if icon != "" {
				a.icon(icon, 15)
			}
			ui.Text(label)
		})
	}
	divider := func() { ui.Box().Style(s.Height(18), s.Width(1), s.Background(t.Stroke.Color), s.MarginX(2)) }
	ui.Row().Label(a.t("library.bulk.toolbarLabel")).Style(a.panel(), s.Position(s.Absolute), s.Left(s.Percent(50)), s.TranslatePercent(-50, 0), s.Bottom(68), s.MaxWidth(s.Percent(96)), s.Wrap(true), s.Align(s.Center), s.Justify(s.Center), s.Gap(4), s.Padding(6, 8, 6, 14), s.Radius(14)).Children(func() {
		ui.Text(a.t("library.bulk.selectedCount", "count", len(members))).Style(s.FontSize(13), s.FontWeight(s.Medium))
		if len(members) == len(page) {
			command("", "library.bulk.deselectAllOnPage", func() { a.selection.Set(map[store.ContentRef]bool{}) })
		} else {
			command("", "library.bulk.selectAllOnPage", func() { a.selection.Set(page) })
		}
		divider()
		command("collection", "library.collection.addToCollection", func() { a.targets = members; a.dialog.Set("move") })
		if len(unpinned) > 0 {
			command("pin", "library.actions.pin", func() { a.bulkChange("pin", unpinned) })
		} else {
			command("pin", "library.actions.unpin", func() { a.bulkChange("unpin", members) })
		}
		if a.catalog.Peek().Collection != "" {
			command("back", "library.collection.removeMember", func() { a.bulkChange("removeFromCollection", members) })
		}
		del := command("remove", "library.actions.deleteArticle", func() { a.targets = local; a.dialog.Set("bulk-delete") }).Style(s.TextColor(t.Danger.Color))
		if len(local) == 0 {
			del.Disabled(true).Tooltip(a.t("library.bulk.deleteLocalOnlyHint"))
		}
		divider()
		command("close", "library.bulk.cancelSelect", func() { a.selection.Set(nil) }).Style(s.TextColor(t.Muted.Color))
	})
}

func (a *App) bulkChange(action string, targets []store.ContentRef) {
	succeeded := 0
	for _, id := range targets {
		var err error
		switch action {
		case "pin", "unpin":
			_, err = a.invoke("library-pin:set", map[string]any{"target": id, "pinned": action == "pin"})
		case "removeFromCollection":
			_, err = a.invoke("library-collection:remove-member", map[string]any{"collectionId": a.catalog.Peek().Collection, "member": id})
		case "delete":
			_, err = a.invoke("article:delete", id.ID)
		}
		if err == nil {
			succeeded++
		}
	}
	if succeeded == 0 {
		if action == "pin" || action == "unpin" {
			a.notify(noticeError, a.t("library.collection.pinSaveFailed"))
		} else {
			a.notify(noticeError, a.t("library.bulk."+action+"FailedToast", "count", len(targets)))
		}
		return
	}
	if action == "delete" {
		a.sound("library.delete_item")
	}
	if failed := len(targets) - succeeded; failed > 0 {
		a.notify(noticeWarning, a.t("library.bulk."+action+"PartialToast", "succeeded", succeeded, "failed", failed))
	} else {
		key := map[string]string{"pin": "pinned", "unpin": "unpinned", "removeFromCollection": "removedFromCollection", "delete": "deleted"}[action]
		a.notify(noticeSuccess, a.t("library.bulk."+key+"Toast", "count", succeeded))
	}
	a.selection.Set(nil)
	a.refresh()
}

func (a *App) dialogBackdrop(name string) (s.Color, float32) {
	switch name {
	case "edit", "create", "rename", "move", "picker", "add-members":
		return a.theme.Background.Alpha(.68), 10
	case "import-web", "import-text", "import-ebook", "import-pdf", "update-release", "licenses":
		return a.theme.Scrim.Color, 3
	}
	return a.theme.Scrim.Color, 0
}

func (a *App) dialogView(name string) {
	if name == "" {
		return
	}
	open := ui.NewSignal(true)
	ui.DialogBase(open, func(back, panel ui.Element) {
		color, _ := a.dialogBackdrop(name)
		back.Style(s.Background(color), s.Padding(24))
		t := a.theme
		panel.Style(a.panel(), s.Padding(22), s.Width(460), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(90)), s.Gap(12),
			s.Shadow(s.BoxShadow{Y: 4, Blur: 16, Color: t.Shadow.Alpha(.12)}, s.BoxShadow{Y: 24, Blur: 48, Spread: -12, Color: t.Shadow.Alpha(.2)}))
		var busy func() bool
		if kind, ok := strings.CutPrefix(name, "import-"); ok {
			busy = a.importForm(kind, panel)
		} else {
			a.dialogContent(name, panel)
		}
		ui.Watch(open.Get, func(shown, _ bool) {
			if shown {
				return
			}
			if busy != nil && busy() {
				open.Set(true)
			} else {
				a.close()
			}
		})
	})
}

func (a *App) dialogContent(name string, panel ui.Element) {
	switch name {
	case "app-lock":
		a.lockDialog(panel)
	case "edit":
		article := a.target.Article
		title, by := ui.NewSignal(article.DisplayTitle()), ui.NewSignal(article.Byline)
		a.title(a.t("library.editMetadata.title"))
		a.hint(a.t("library.editMetadata.description"))
		invalid := func() bool { return strings.TrimSpace(title.Get()) == "" }
		save := func() {
			if strings.TrimSpace(title.Peek()) == "" {
				return
			}
			if a.save("article:update-metadata", map[string]string{"articleId": article.ID, "title": title.Peek(), "byline": by.Peek()}) {
				a.close()
			}
		}
		ui.Text(a.t("library.editMetadata.titleLabel"))
		a.input(title, a.t("library.editMetadata.titleLabel"), a.t("library.editMetadata.titlePlaceholder"), save).Focus()
		ui.Text(a.t("library.editMetadata.authorLabel"))
		a.input(by, a.t("library.editMetadata.authorLabel"), a.t("library.editMetadata.authorPlaceholder"), save)
		a.submitRow(a.t("library.editMetadata.save"), invalid, save)
	case "delete", "bulk-delete", "delete-collection":
		title := a.t("library.actions.deleteArticleConfirmTitle", "title", a.target.Title())
		detail := a.t("library.actions.deleteArticleConfirmDescription")
		label := a.t("library.actions.deleteArticleConfirm")
		channel := "article:delete"
		if name == "bulk-delete" {
			title = a.t("library.bulk.deleteConfirmTitle", "count", len(a.targets))
			if skipped := len(a.selection.Peek()) - len(a.targets); skipped > 0 {
				detail = a.t("library.bulk.deleteConfirmDescriptionWithSkipped", "count", len(a.targets), "skipped", skipped)
			} else {
				detail = a.t("library.bulk.deleteConfirmDescription", "count", len(a.targets))
			}
			label = a.t("library.bulk.deleteConfirmAction", "count", len(a.targets))
		} else if name == "delete-collection" {
			title = a.t("library.collection.deleteConfirmTitle", "name", a.target.Title())
			detail = a.t("library.collection.deleteConfirmDescription")
			label = a.t("library.collection.deleteConfirm")
			channel = "library-collection:delete"
		}
		a.title(title)
		a.hint(detail)
		a.submitRow(label, nil, func() {
			a.close()
			if name == "bulk-delete" {
				a.bulkChange("delete", a.targets)
				return
			}
			if _, err := a.invoke(channel, a.targets[0].ID); err != nil {
				a.notify(noticeError, a.t("library.actions.deleteArticleFailed"))
				return
			}
			a.refresh()
			a.sound("library.delete_item")
		})
	case "create", "rename", "move":
		a.collectionForm(name)
	case "picker", "add-members":
		id := a.catalog.Peek().Collection
		if name == "add-members" {
			id = a.target.Collection.ID
		}
		a.collectionPicker(id)
	case "restore-database", "full-restore", "clear-log", "clear-browser-capture":
		action := dataActions[name]
		a.title(a.t("settings.data." + action.confirm + "Title"))
		a.hint(a.t("settings.data." + action.confirm + "Description"))
		confirm := action.confirm
		if name == "full-restore" {
			confirm = "restoreDatabaseConfirm"
		}
		a.submitRow(a.t("settings.data."+confirm), nil, func() { a.close(); a.runDataAction(name) })
	case "profile":
		panel.Style(s.Width(720), s.Padding(18), s.Gap(18))
		a.profile()
	case "remove-provider":
		key := "deleteProviderConfirmDescription"
		if a.provider.PresetID == "chatgpt" {
			key = "deleteChatGptProviderConfirmDescription"
		}
		a.title(a.t("settings.models.deleteProviderConfirmTitle", "name", a.provider.Name))
		a.hint(a.t("settings.models." + key))
		a.submitRow(a.t("settings.models.deleteProviderConfirm"), nil, func() {
			if a.save("provider:delete", a.provider.ID) {
				a.close()
			}
		})
	case "remove-model":
		a.title(a.t("settings.models.localMemory.removeTitle"))
		a.hint(a.t("settings.models.localMemory.removeDescription"))
		a.submitRow(a.t("settings.models.localMemory.remove"), nil, func() {
			if a.save("reading-memory:model:remove", nil) {
				a.close()
			}
		})
	case "provider":
		panel.Style(s.Width(880), s.Padding(22))
		a.providerForm()
	case "agent":
		panel.Style(s.Width(560), s.MaxHeight(s.Percent(94)), s.Padding(0), s.Gap(0), s.Overflow(s.Clip))
		a.agentForm()
	case "update-release":
		a.updateReleaseDialog(panel)
	case "licenses":
		a.licensesDialog(panel)
	}
}

func (a *App) collectionForm(mode string) {
	name := ui.NewSignal("")
	switch mode {
	case "rename":
		name = ui.NewSignal(a.target.Title())
		a.title(a.t("library.collection.renameTitle"))
		a.hint(a.t("library.collection.renameDescription"))
	case "create":
		a.title(a.t("library.collection.create"))
		a.hint(a.t("library.collection.createDescription"))
	case "move":
		a.title(a.t("library.collection.addToCollection"))
		cols := a.data.Peek().Collections
		if len(cols) == 0 {
			a.hint(a.t("library.collection.manageEmpty"))
		} else {
			ui.ScrollView().Style(s.MaxHeight(240)).Children(func() {
				for _, col := range cols {
					a.menuItem("collection", col.Name, func() {
						if a.save("library-collection:add-members", map[string]any{"collectionId": col.ID, "members": a.targets}) {
							a.sound("library.collection_drop")
							a.close()
							a.selection.Set(nil)
						}
					})
				}
			})
		}
	}
	save := func() {
		value := strings.TrimSpace(name.Peek())
		if value == "" {
			return
		}
		if mode == "rename" {
			if a.save("library-collection:rename", map[string]string{"collectionId": a.target.Collection.ID, "name": value}) {
				a.close()
			}
			return
		}
		input := map[string]any{"name": value}
		if mode == "move" {
			input["members"] = a.targets
		}
		out, err := a.invoke("library-collection:create", input)
		if err != nil {
			a.notify(noticeError, a.t("library.collection.saveFailed"))
			return
		}
		col := out.(map[string]any)["collection"].(store.Collection)
		a.close()
		a.refresh()
		a.collection(col.ID)
	}
	a.input(name, a.t("library.collection.nameLabel"), a.t("library.collection.namePlaceholder"), save).Focus()
	a.submitRow(a.t("library.collection.saveName"), func() bool { return strings.TrimSpace(name.Get()) == "" }, save)
}

func (a *App) collectionPicker(id string) {
	a.title(a.t("library.collection.pickerTitle"))
	query := ui.NewSignal("")
	a.input(query, a.t("library.collection.pickerSearchLabel"), a.t("library.collection.pickerSearchPlaceholder"), nil).Focus()
	ui.ScrollView().Style(s.MaxHeight(360)).Children(func() {
		ui.Dynamic(func() {
			out, err := a.invoke("library-catalog:list", store.LibraryCatalogListInput{Query: query.Get(), Scope: store.LibraryCatalogScope{Kind: "picker", CollectionID: id}, PageSize: 100})
			result, _ := out.(store.LibraryCatalogListResult)
			if err != nil || len(result.Entities) == 0 {
				a.hint(a.t("library.collection.pickerNoItems"))
				return
			}
			for _, e := range result.Entities {
				a.menuItem("add", e.Title(), func() { a.addToCollection(id, e) })
			}
		})
	})
	ui.Button(a.t("common.cancel")).Style(a.flat()).OnClick(a.close)
}
