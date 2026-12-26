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
			action("remove", "collection.delete", "delete-collection").Style(s.TextColor(a.theme.Danger.Color))
		default:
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
	var local, members []store.ContentRef
	allPinned := true
	for _, e := range items {
		id := ref(e)
		if !selected[id] {
			continue
		}
		if !e.Pinned {
			allPinned = false
		}
		if id.Kind != "collection" {
			members = append(members, id)
		}
		if id.Kind == "article" {
			local = append(local, id)
		}
	}
	ui.Text(a.t("library.bulk.selectedCount", "count", len(selected)))
	selectLabel := "library.bulk.selectAllOnPage"
	if len(selected) == len(items) {
		selectLabel = "library.bulk.deselectAllOnPage"
	}
	a.iconButton("select", a.t(selectLabel), func() {
		next := map[store.ContentRef]bool{}
		if len(selected) != len(items) {
			for _, item := range items {
				next[ref(item)] = true
			}
		}
		a.selection.Set(next)
	})
	pin := "library.actions.pin"
	if allPinned {
		pin = "library.actions.unpin"
	}
	a.iconButton("pin", a.t(pin), func() {
		for id := range selected {
			if _, err := a.invoke("library-pin:set", map[string]any{"target": id, "pinned": !allPinned}); err != nil {
				a.notice.Set(a.t("common.saveFailed"))
				break
			}
		}
		a.selection.Set(nil)
		a.refresh()
	}).Disabled(len(selected) == 0)
	a.iconButton("collection", a.t("library.collection.addToCollection"), func() { a.targets = members; a.dialog.Set("move") }).Disabled(len(members) == 0)
	a.iconButton("remove", a.t("library.actions.deleteArticle"), func() { a.targets = local; a.dialog.Set("bulk-delete") }).Disabled(len(local) == 0)
}

func (a *App) collectionTitle(id string) {
	for _, c := range a.data.Peek().Collections {
		if c.ID != id {
			continue
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(12), s.PaddingY(8)).Children(func() {
			a.iconButton("back", a.t("library.collection.back"), func() { a.collection("") })
			a.title(c.Name)
			ui.Spacer()
			ui.Button(a.t("library.collection.addExisting")).Style(a.raised()).OnClick(func() { a.dialog.Set("picker") })
		})
	}
}

func (a *App) dialogView(name string, panel ui.Element) {
	panel.Style(a.panel(), s.Padding(22), s.Width(460), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(90)), s.Gap(12))
	switch name {
	case "app-lock":
		a.lockDialog(panel)
	case "edit":
		article := a.target.Article
		title, by := ui.NewSignal(article.Title), ui.NewSignal(article.Byline)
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
			detail = a.t("library.bulk.deleteConfirmDescription", "count", len(a.targets))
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
			for _, id := range a.targets {
				if _, err := a.invoke(channel, id.ID); err != nil {
					a.notice.Set(a.t("library.actions.deleteArticleFailed"))
					break
				}
			}
			a.selection.Set(nil)
			a.refresh()
			a.sound("library.delete_item")
		})
	case "create", "rename", "move":
		a.collectionForm(name)
	case "picker":
		a.collectionPicker()
	case "restore-database", "full-restore":
		prefix := "restoreDatabaseConfirm"
		if name == "full-restore" {
			prefix = "fullRestoreConfirm"
		}
		a.title(a.t("settings.data." + prefix + "Title"))
		a.hint(a.t("settings.data." + prefix + "Description"))
		a.submitRow(a.t("settings.data.restoreDatabaseConfirm"), nil, func() { a.close(); a.runBackup(name) })
	case "profile":
		panel.Style(s.Width(720), s.Padding(18), s.Gap(16))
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
	default:
		a.importForm(strings.TrimPrefix(name, "import-"), panel)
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
			a.notice.Set(a.t("library.collection.saveFailed"))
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

func (a *App) collectionPicker() {
	id := a.catalog.Peek().Collection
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
				a.menuItem("add", e.Title(), func() {
					if a.save("library-collection:add-members", map[string]any{"collectionId": id, "members": []store.ContentRef{ref(e)}}) {
						a.sound("library.collection_drop")
						a.close()
					}
				})
			}
		})
	})
	ui.Button(a.t("common.cancel")).Style(a.flat()).OnClick(a.close)
}
