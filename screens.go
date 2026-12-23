package main

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"fileview/internal/model"
)

// ---------- Home screen ----------

var (
	dropZone    = s.Of(s.Height(220), s.Radius(12), s.BorderWidth(2), s.BorderColor(s.Palette.Border), s.Align(s.Center), s.Justify(s.Center), s.Gap(12))
	dropZoneHot = s.Of(dropZone, s.BorderColor(s.Palette.Accent), s.Background(s.Palette.Surface))
	recentRow   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(6, 8), s.Radius(6), s.Width(s.Fill))
)

func (a *app) homeScreen() {
	ui.Column().Style(s.Grow(1), s.Padding(24, 32), s.Gap(12)).Children(func() {
		over := ui.NewSignal(false)
		ui.Column().
			Style(s.Dynamic(func() s.Attr {
				if over.Get() {
					return dropZoneHot
				}
				return dropZone
			})).
			OnFileDragOver(over.Set).
			OnFileDrop(func(files []string) {
				if len(files) == 1 {
					if fi, err := os.Stat(files[0]); err == nil && fi.IsDir() {
						a.openFolder(files[0])
					}
				}
			}).
			Children(func() {
				ui.Icon(icFolder).Style(s.Width(48), s.Height(48), s.TextColor(s.Palette.TextMuted))
				ui.Text("Drop a folder here").Style(s.FontSize(22), s.FontWeight(s.Bold))
				ui.Text("or").Style(muted)
				ui.PrimaryButton("").Label("Select Folder").OnClick(func() { a.pickFolder() }).Children(func() {
					ui.Icon(icFolderOpen)
					ui.Text("Select Folder…").Style(s.NoWrap(true))
				})
			})
		// Recent folders, clickable rows.
		ui.Show(func() bool { return len(a.store.Recents) > 0 }, func() {
			ui.Text("Recent folders").Style(s.Of(muted, s.FontWeight(s.Bold)))
			ui.List(func() []string { return a.store.Recents }, func(r string) string { return r }, func(r string, _ ui.ListRow) {
				ui.Row().Style(recentRow).Children(func() {
					ui.Icon(icFolder).Style(s.TextColor(s.Palette.TextMuted))
					ui.Text(r).Style(s.Grow(1), s.NoWrap(true))
					ui.Text(filepath.Base(r)).Style(muted)
				})
			}).RowStyle(s.Of(s.Radius(6), s.Hover(s.Background(s.Palette.SurfaceHover)))).OnActivate(func(r string) { a.openFolder(r) }).Label("Recent folders").Style(s.Grow(1))
		}, nil)
	})
}

// pickFolder opens the system folder picker.
func (a *app) pickFolder() {
	c := a.uiCtx
	parent := mygo.CurrentWindow()
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:    parent,
			Title:     "Select Folder",
			Directory: true,
		})
		if err != nil || len(paths) == 0 || paths[0] == "" {
			return
		}
		c.After(0, func() { a.openFolder(paths[0]) })
	}()
}

// openFolder loads dir and switches to the folder screen.
func (a *app) openFolder(dir string) {
	if a.watch != nil {
		a.watch()
		a.watch = nil
	}
	a.folder.Set(dir)
	entries, err := model.Read(dir)
	if err != nil {
		log.Printf("read %s: %v", dir, err)
		entries = nil
	}
	a.editingHeader.Set(0)
	a.selected.Clear()
	a.entries.Set(entries)
	a.store.AddRecent(dir)
	a.saveStore()
	a.showScreen("folder")
	a.startWatcher()
}

// goHome resets the folder state and returns to home.
func (a *app) goHome() {
	if a.watch != nil {
		a.watch()
		a.watch = nil
	}
	a.folder.Set("")
	a.editingHeader.Set(0)
	a.selected.Clear()
	a.entries.Set(nil)
	a.screen.Set("home")
}

// startWatcher watches a.folder for file changes and reconciles.
func (a *app) startWatcher() {
	if a.folder.Get() == "" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.watch = cancel
	w, err := mygo.WatchFiles(ctx, a.folder.Get(), mygo.FileWatchOptions{})
	if err != nil {
		log.Printf("watch %s: %v", a.folder, err)
		return
	}
	c := a.uiCtx
	if c == nil {
		// No window yet (started with -folder): the view sets uiCtx and the
		// first screen build shows the folder content anyway.
		return
	}
	go func() {
		defer w.Close()
		for {
			events, err := w.Next(ctx)
			if err != nil {
				return
			}
			_ = events
			// Reconcile on the main thread.
			c.After(0, func() {
				if a.folder.Get() == "" {
					return
				}
				entries := model.Reconcile(a.entries.Peek(), a.folder.Get())
				a.entries.Set(entries)
				for _, id := range a.selected.PeekKeys() {
					if entryIndexByID(entries, id) < 0 {
						a.selected.Delete(id)
					}
				}
				a.save()
			})
		}
	}()
}

// save writes file_groups.yaml for the current folder.
func (a *app) save() {
	if a.folder.Get() == "" {
		return
	}
	if err := model.Write(a.folder.Get(), a.entries.Peek()); err != nil {
		log.Printf("write: %v", err)
	}
}

// saveStore persists the profile store.
func (a *app) saveStore() {
	if err := a.store.Save(); err != nil {
		log.Printf("store: %v", err)
	}
}

// ---------- Folder screen ----------

const (
	entryRowHeight float32 = 24
	sectionGap     float32 = 18
	headerFileGap  float32 = 4
	fileGap        float32 = 2
)

var (
	headerRow = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Padding(0, 2, 0, 8), s.Width(s.Fill), s.Height(entryRowHeight))
	fileRow   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(0, 8, 0, 28), s.Width(s.Fill), s.Height(entryRowHeight))
)

var isMacOS = runtime.GOOS == "darwin"

func (a *app) folderScreen() {
	ui.Shortcut(ui.Cmd, ui.KeyN, func() { a.addHeader() })
	ui.Shortcut(ui.Cmd, ui.KeyO, func() { a.openSelectedFromKeyboard() })
	ui.Shortcut(0, ui.KeyF2, func() { a.editSelectedHeader() })
	ui.Column().Style(s.Grow(1), s.Padding(16, 20)).OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 {
			a.selected.Clear()
		}
	}).Children(func() {
		// Toolbar row: Add Section (plain style) pushed to the right edge.
		ui.Row().Style(s.Gap(8), s.Margin(0, 0, 12, 0)).Children(func() {
			ui.Box().Style(s.Grow(1))
			ui.Button("").Label("Add Section").Tooltip("Add a section header (Ctrl+N)").Style(ghostBtn).OnClick(func() { a.addHeader() }).Children(func() {
				ui.Icon(icPlus)
				ui.Text("Add Section").Style(s.NoWrap(true))
			})
		})
		// The list, or the empty state.
		ui.Show(func() bool { return len(a.entries.Get()) == 0 }, func() {
			ui.Text(func() string {
				if hasSubdirs(a.folder.Get()) {
					return "No file in this folder\nsubfolders are hidden by design"
				}
				return "No files in this folder"
			}).Style(s.Of(muted, s.FontSize(14))).Label("Empty folder")
		}, func() {
			a.entriesList()
		})
	})
}

// entriesList renders the entries with drag reorder, selection, inline
// header rename, and double-click open.
func (a *app) entriesList() {
	list := ui.List(a.entries, func(e model.Entry) int {
		// IDs are unique and survive renaming and reordering, so equal
		// section titles never share a row.
		return e.ID
	}, func(e model.Entry, r ui.ListRow) {
		if e.IsHeader {
			a.headerRowView(e, r)
		} else {
			a.fileRowView(e, r)
		}
	}).RowStyle(s.Of(s.Direction(s.Horizontal))).
		SelectMany(a.selected).
		SelectionColor(s.Transparent).
		SelectionTextColor(s.Palette.Text).
		OnActivate(func(e model.Entry) {
			if e.IsHeader {
				a.startHeaderEdit(e.ID)
				return
			}
			a.openFile(e)
		}).Reorder(func(rows []int, to int) {
		entries := a.entries.Peek()
		if to > len(entries) {
			to = len(entries)
		}
		a.entries.Set(ui.MoveItems(entries, rows, to))
		a.save()
	}).Label("Files").Style(s.Grow(1))
	a.entriesListEl = list
	list.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 {
			a.selected.Clear()
		}
	})
	list.OnKey(func(k ui.KeyEvent) bool {
		if a.editingHeader.Peek() != 0 {
			return false
		}
		if k.Mods == 0 && k.Key == ui.KeyEnter {
			return a.handleEnter()
		}
		if k.Mods != ui.Alt || (k.Key != ui.KeyUp && k.Key != ui.KeyDown) {
			return false
		}
		if a.selected.PeekLen() == 0 {
			return false
		}
		return a.moveSelected(k.Key == ui.KeyDown)
	})
}

// openFile opens a file entry with the system default app.
func (a *app) openFile(e model.Entry) {
	if e.IsHeader || a.openPath == nil {
		return
	}
	if err := a.openPath(filepath.Join(a.folder.Get(), e.File)); err != nil {
		log.Printf("open %s: %v", e.File, err)
	}
}

// openSelectedFromKeyboard opens the chosen file, as Ctrl/Cmd+O does. A
// selected section or a multi-selection does nothing.
func (a *app) openSelectedFromKeyboard() bool {
	if a.selected.PeekLen() == 0 {
		return false
	}
	if a.selected.PeekLen() == 1 {
		if e := a.entryByID(a.selected.PeekKeys()[0]); e != nil && !e.IsHeader {
			a.openFile(*e)
		}
	}
	return true
}

// handleEnter follows each platform's file-manager habit: Enter opens on
// Windows and Linux, while on macOS it edits a selected section title.
func (a *app) handleEnter() bool {
	if isMacOS {
		if a.selected.PeekLen() == 0 {
			return false
		}
		a.editSelectedHeader()
		return true
	}
	return a.openSelectedFromKeyboard()
}

// moveSelected moves all chosen rows one place down or up, keeping their
// order. Moving down anchors on the lowest selected row, moving up on the
// highest, so the whole selection passes the adjacent unselected row.
func (a *app) moveSelected(down bool) bool {
	ids := a.selected.PeekKeys()
	if len(ids) == 0 {
		return false
	}
	chosen := make(map[int]bool, len(ids))
	for _, id := range ids {
		chosen[id] = true
	}
	entries := a.entries.Peek()
	var rows []int
	minRow, maxRow := -1, -1
	for i, e := range entries {
		if !chosen[e.ID] {
			continue
		}
		rows = append(rows, i)
		if minRow < 0 {
			minRow = i
		}
		maxRow = i
	}
	if len(rows) == 0 {
		return false
	}
	var to int
	if down {
		if maxRow >= len(entries)-1 {
			return true
		}
		to = maxRow + 2
	} else {
		if minRow <= 0 {
			return true
		}
		to = minRow - 1
	}
	a.entries.Set(ui.MoveItems(entries, rows, to))
	a.save()
	return true
}

// deletePill is the cross icon in a pill, shown at the row's right.
var deletePill = s.Of(
	s.Radius(999),
	s.Padding(2, 8),
	s.Background(s.Transparent),
	s.BorderWidth(0),
	s.Hover(s.Background(s.Palette.SurfaceHover)),
)

var (
	// headerTitle fills the row at the same size as the edit field.
	headerTitle = s.Of(
		s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text),
		s.Grow(1), s.NoWrap(true),
	)
	// headerTitleInput is a borderless field that fills the row without
	// shifting the title. Its colors are explicit so selected and hovered
	// rows stay readable.
	headerTitleInput = s.Of(
		s.Grow(1), s.MinWidth(0), s.Height(entryRowHeight), s.Padding(1, 0), s.Radius(4),
		s.BorderWidth(0), s.Background(s.Transparent),
		s.TextColor(s.Palette.Text), s.CaretColor(s.Palette.Text),
		s.FontSize(16), s.FontWeight(s.Bold),
	)
)

// rowGapAt returns the vertical space before the entry at index i:
// 18px before a new section, 4px after a section header, and 2px between
// files. The first entry has no leading space.
func (a *app) rowGapAt(i int) float32 {
	entries := a.entries.Get()
	if i <= 0 || i >= len(entries) {
		return 0
	}
	if entries[i].IsHeader {
		return sectionGap
	}
	if entries[i-1].IsHeader {
		return headerFileGap
	}
	return fileGap
}

// rowShell wraps a row's 24px visual area in its top spacing, so the space
// between groups stays outside the hover and selection background.
func (a *app) rowShell(r ui.ListRow, body func()) {
	ui.Box().Style(s.Dynamic(func() s.Attr {
		return s.Of(s.Width(s.Fill), s.Padding(a.rowGapAt(r.Index()), 0, 0, 0))
	})).Children(body)
}

// rowBackground highlights a chosen row inside its 24px visual area.
func rowBackground(r ui.ListRow) s.Attr {
	return s.Dynamic(func() s.Attr {
		if r.Selected() {
			return s.Background(s.Palette.SurfaceHover)
		}
		return s.Background(s.Transparent)
	})
}

// headerRowView renders a section header with inline rename and a pill
// delete button that shows on hover at the row's right edge.
func (a *app) headerRowView(e model.Entry, r ui.ListRow) {
	hover := ui.NewSignal(false)
	a.rowShell(r, func() {
		ui.Row().Style(headerRow, rowBackground(r), s.Hover(s.Background(s.Palette.SurfaceHover))).OnHover(hover.Set).Children(func() {
			ui.Show(func() bool { return a.editingHeader.Get() == e.ID }, func() {
				a.headerTitleEditor(e)
			}, func() {
				ui.Text(e.Header).Style(headerTitle)
			})
			// The cross shows on the selected or hovered row and keeps its place
			// so the row never shifts.
			vis := s.Dynamic(func() s.Attr {
				if hover.Get() || r.Selected() {
					return s.Attr{}
				}
				return s.Opacity(0)
			})
			ui.Button("").Label("Delete section (files move to the previous section)").Tooltip("Delete section").Style(s.Of(deletePill, vis)).OnClick(func() {
				a.deleteHeaderByID(e.ID)
			}).Children(func() {
				ui.Icon(icX)
			})
		})
	})
}

// headerTitleEditor shows the borderless title field filling the row.
func (a *app) headerTitleEditor(e model.Entry) {
	input := ui.TextInputBase(a.headerDraft)
	input.Label("Section title")
	input.Style(headerTitleInput)
	input.FocusRing(false)
	input.OnSubmit(func() { a.finishHeaderEdit(e.ID, true) })
	input.OnTextKey(func(k ui.TextKey) bool {
		if k.Key == ui.KeyEscape && k.Mods == 0 {
			a.finishHeaderEdit(e.ID, false)
			return true
		}
		return false
	})
	input.OnFocus(func(focused bool) {
		if !focused {
			a.finishHeaderEdit(e.ID, true)
		}
	})
	input.AutoFocus()
	input.SetTextSelection(0, utf8.RuneCountInString(a.headerDraft.Peek()))
}

// fileRowView renders a file entry: name without its extension, plus an
// extension badge.
func (a *app) fileRowView(e model.Entry, r ui.ListRow) {
	// Files inside a subfolder section show their own name; the section
	// title already names the folder, while the entry keeps its relative
	// path for opening and reconciliation.
	name := filepath.Base(e.File)
	a.rowShell(r, func() {
		ui.Row().Style(fileRow, rowBackground(r), s.Hover(s.Background(s.Palette.SurfaceHover))).Children(func() {
			ui.Text(strings.TrimSuffix(name, filepath.Ext(name))).Style(s.NoWrap(true))
			ui.Text(extOf(name)).Style(s.Of(muted, s.FontSize(10), s.Padding(2, 6), s.Radius(4), s.Background(s.Palette.Surface)))
		})
	})
}

func extOf(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	ext = strings.TrimPrefix(ext, ".")
	if len(ext) > 4 {
		ext = ext[:4]
	}
	if ext == "" {
		ext = "file"
	}
	return ext
}

// entryIndexByID returns the index of the entry with the given ID, or -1.
func entryIndexByID(entries []model.Entry, id int) int {
	for i := range entries {
		if entries[i].ID == id {
			return i
		}
	}
	return -1
}

// entryByID returns a copy of the entry with the given ID, or nil.
func (a *app) entryByID(id int) *model.Entry {
	entries := a.entries.Peek()
	i := entryIndexByID(entries, id)
	if i < 0 {
		return nil
	}
	e := entries[i]
	return &e
}

// nextSectionTitle returns a default title not used by any current section.
func nextSectionTitle(entries []model.Entry) string {
	taken := make(map[string]bool, len(entries))
	for _, e := range entries {
		if e.IsHeader {
			taken[e.Header] = true
		}
	}
	const base = "New Section"
	if !taken[base] {
		return base
	}
	for n := 2; ; n++ {
		candidate := base + " " + strconv.Itoa(n)
		if !taken[candidate] {
			return candidate
		}
	}
}

// editSelectedHeader starts editing the chosen section, as F2 does.
func (a *app) editSelectedHeader() {
	for _, e := range a.entries.Peek() {
		if e.IsHeader && a.selected.PeekHas(e.ID) {
			a.startHeaderEdit(e.ID)
			return
		}
	}
}

// startHeaderEdit opens the title of the section with the given ID for
// editing. Any previous edit is committed first.
func (a *app) startHeaderEdit(id int) {
	current := a.entryByID(id)
	if current == nil || !current.IsHeader {
		return
	}
	if prev := a.editingHeader.Peek(); prev != 0 {
		if prev == id {
			return
		}
		a.finishHeaderEdit(prev, true)
		current = a.entryByID(id)
		if current == nil || !current.IsHeader {
			return
		}
	}
	a.selected.Replace(id)
	a.headerDraft.Set(current.Header)
	a.editingHeader.Set(id)
}

// finishHeaderEdit ends the edit of section id, keeping the typed title
// unless keep is false. Blank or whitespace-only titles keep the old one.
func (a *app) finishHeaderEdit(id int, keep bool) {
	if id == 0 || a.editingHeader.Peek() != id {
		return
	}
	draft := a.headerDraft.Peek()
	a.editingHeader.Set(0)
	if keep {
		if name := strings.TrimSpace(draft); name != "" {
			if current := a.entryByID(id); current != nil && current.IsHeader && current.Header != name {
				a.renameHeaderByID(id, name)
			}
		}
	}
	a.restoreEntriesFocus()
}

// restoreEntriesFocus gives focus back to the folder list once the title
// field is gone, unless another edit or screen took over.
func (a *app) restoreEntriesFocus() {
	c := a.uiCtx
	if c == nil {
		return
	}
	c.After(0, func() {
		if a.screen.Peek() == "folder" && a.editingHeader.Peek() == 0 && a.entriesListEl != nil {
			a.entriesListEl.Focus()
		}
	})
}

// addHeader appends a new section, reveals and selects it, and opens its
// title for editing.
func (a *app) addHeader() {
	if a.screen.Get() != "folder" {
		return
	}
	entries := a.entries.Peek()
	header := model.Entry{ID: model.NextEntryID(), IsHeader: true, Header: nextSectionTitle(entries)}
	entries = append(slices.Clone(entries), header)
	a.entries.Set(entries)
	a.selected.Replace(header.ID)
	a.save()
	a.startHeaderEdit(header.ID)
	a.revealHeader(header.ID)
}

// revealHeader scrolls a section into view so its newly opened editor can
// mount and take focus.
func (a *app) revealHeader(id int) {
	c := a.uiCtx
	if c == nil {
		return
	}
	c.After(0, func() {
		if a.screen.Peek() != "folder" || a.editingHeader.Peek() != id {
			return
		}
		idx := entryIndexByID(a.entries.Peek(), id)
		if idx < 0 || a.entriesListEl == nil {
			return
		}
		a.entriesListEl.ScrollTo(idx, s.End)
	})
}

// renameHeaderByID updates the title of the section with the given ID.
func (a *app) renameHeaderByID(id int, title string) {
	entries := slices.Clone(a.entries.Peek())
	i := entryIndexByID(entries, id)
	if i < 0 || !entries[i].IsHeader {
		return
	}
	entries[i].Header = title
	a.entries.Set(entries)
	a.save()
}

// deleteHeaderByID removes the section with the given ID and merges its
// files into the previous section (or the default group when none).
func (a *app) deleteHeaderByID(id int) {
	entries := a.entries.Peek()
	i := entryIndexByID(entries, id)
	if i < 0 || !entries[i].IsHeader {
		return
	}
	// Find the section extent: header plus its files.
	end := i + 1
	for end < len(entries) && !entries[end].IsHeader {
		end++
	}
	files := slices.Clone(entries[i+1 : end])
	// Target: after the previous header, else the very top (default group).
	target := 0
	for j := i - 1; j >= 0; j-- {
		if entries[j].IsHeader {
			target = j + 1
			break
		}
	}
	out := slices.Concat(entries[:i], entries[end:])
	a.entries.Set(slices.Insert(out, target, files...))
	if a.editingHeader.Peek() == id {
		a.editingHeader.Set(0)
	}
	a.selected.Delete(id)
	a.save()
}

// hasSubdirs reports whether dir has subdirectories.
func hasSubdirs(dir string) bool {
	if dir == "" {
		return false
	}
	des, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, de := range des {
		if de.IsDir() {
			return true
		}
	}
	return false
}
