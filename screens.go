package main

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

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

var (
	headerRow = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(10, 8, 4, 8))
	fileRow   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(3, 8, 3, 8))
)

func (a *app) folderScreen() {
	ui.Column().Style(s.Grow(1), s.Padding(16, 20)).Children(func() {
		// Toolbar row: Add Section (plain style) pushed to the right edge.
		ui.Row().Style(s.Gap(8), s.Margin(0, 0, 12, 0)).Children(func() {
			ui.Box().Style(s.Grow(1))
			ui.Button("").Label("Add Section").Tooltip("Add a section header (Ctrl+K)").Style(ghostBtn).OnClick(func() { a.addHeader() }).Children(func() {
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

// entriesList renders the entries with drag reorder, inline header rename,
// and double-click open.
func (a *app) entriesList() {
	ui.List(a.entries, func(e model.Entry) string {
		if e.IsHeader {
			return "h:" + strconvI(headerOrdinal(a.entries.Peek(), e)) + ":" + e.Header
		}
		return "f:" + e.File
	}, func(e model.Entry, r ui.ListRow) {
		if e.IsHeader {
			a.headerRowView(e, r)
		} else {
			a.fileRowView(e)
		}
	}).RowStyle(s.Of(s.Direction(s.Horizontal), s.Radius(6), s.Hover(s.Background(s.Palette.SurfaceHover)))).OnActivate(func(e model.Entry) {
		if !e.IsHeader {
			mygo.Shell.OpenPath(filepath.Join(a.folder.Get(), e.File))
		}
	}).Reorder(func(rows []int, to int) {
		entries := a.entries.Peek()
		if to > len(entries) {
			to = len(entries)
		}
		a.entries.Set(ui.MoveItems(entries, rows, to))
		a.save()
	}).Label("Files").Style(s.Grow(1))
}

// deletePill is the cross icon in a pill, shown at the row's right.
var deletePill = s.Of(
	s.Radius(999),
	s.Padding(2, 8),
	s.Background(s.Transparent),
	s.BorderWidth(0),
	s.Hover(s.Background(s.Palette.SurfaceHover)),
)

// headerRowView renders a section header with inline rename and a pill
// delete button that shows on hover at the row's right edge.
func (a *app) headerRowView(e model.Entry, r ui.ListRow) {
	title := ui.NewSignal(e.Header)
	hover := ui.NewSignal(false)
	// Handlers run untracked: read the row's index at action time.
	at := func() int { return ui.Untrack(r.Index) }
	ui.Row().Style(headerRow).OnHover(hover.Set).Children(func() {
		ui.EditableText(title).Style(s.FontSize(16), s.FontWeight(s.Bold), s.Grow(1))
		// The cross shows only while hovered; it keeps its place so the
		// row never shifts.
		vis := s.Dynamic(func() s.Attr {
			if hover.Get() {
				return s.Attr{}
			}
			return s.Opacity(0)
		})
		ui.Button("").Label("Delete section (files move to the previous section)").Tooltip("Delete section").Style(s.Of(deletePill, vis)).OnClick(func() {
			a.deleteHeaderAt(at())
		}).Children(func() {
			ui.Icon(icX)
		})
	})
	ui.Watch(title.Get, func(new, old string) {
		if old == "" || new == "" || old == new {
			return
		}
		a.renameHeaderAt(at(), new)
	})
}

// fileRowView renders a file entry: name without its extension, plus an
// extension badge.
func (a *app) fileRowView(e model.Entry) {
	ui.Row().Style(fileRow).Children(func() {
		ui.Text(strings.TrimSuffix(e.File, filepath.Ext(e.File))).Style(s.Grow(1), s.NoWrap(true))
		ui.Text(extOf(e.File)).Style(s.Of(muted, s.FontSize(10), s.Padding(2, 6), s.Radius(4), s.Background(s.Palette.Surface)))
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

func strconvI(i int) string {
	return strconv.Itoa(i)
}

// addHeader inserts a new section header at the end.
func (a *app) addHeader() {
	if a.screen.Get() != "folder" {
		return
	}
	entries := append(slices.Clone(a.entries.Peek()), model.Entry{IsHeader: true, Header: "New Header"})
	a.entries.Set(entries)
	a.save()
}

// renameHeaderAt updates the header text of the section row at index i.
func (a *app) renameHeaderAt(i int, new string) {
	entries := slices.Clone(a.entries.Peek())
	if i < 0 || i >= len(entries) || !entries[i].IsHeader {
		return
	}
	entries[i].Header = new
	a.entries.Set(entries)
	a.save()
}

// deleteHeaderAt removes the section at index i and merges its files into
// the previous section (or the default group when none).
func (a *app) deleteHeaderAt(i int) {
	entries := a.entries.Peek()
	if i < 0 || i >= len(entries) || !entries[i].IsHeader {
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

// headerOrdinal finds the 1-based ordinal of a header in entries.
func headerOrdinal(entries []model.Entry, e model.Entry) int {
	n := 0
	for _, x := range entries {
		if x.IsHeader {
			n++
			if x.Header == e.Header {
				return n
			}
		}
	}
	return n
}
