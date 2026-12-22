package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"fileview/internal/model"
)

func newFolderTester(t *testing.T, groups string, files ...string) (*app, *ui.Tester) {
	t.Helper()
	dir := t.TempDir()
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if groups != "" {
		if err := os.WriteFile(filepath.Join(dir, model.GroupsFile), []byte(groups), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := model.Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp()
	a.folder.Set(dir)
	a.entries.Set(entries)
	a.screen.Set("folder")
	tt := ui.NewTester(func() {
		a.uiCtx = ui.Current()
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			a.folderScreen()
		})
	}, 700, 420)
	t.Cleanup(tt.Close)
	return a, tt
}

func headersOf(entries []model.Entry) []model.Entry {
	var out []model.Entry
	for _, e := range entries {
		if e.IsHeader {
			out = append(out, e)
		}
	}
	return out
}

func countText(tt *ui.Tester, want string) int {
	n := 0
	for _, text := range tt.Texts() {
		if text == want {
			n++
		}
	}
	return n
}

func TestAddSectionOpensEditorAndKeepsEqualTitles(t *testing.T) {
	a, tt := newFolderTester(t, "", "one.txt", "two.txt")

	if err := tt.Click("Add Section"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(400 * time.Millisecond)
	tt.Type("Agenda")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()

	headers := headersOf(a.entries.Peek())
	if len(headers) != 1 || headers[0].Header != "Agenda" {
		t.Fatalf("after typing: headers = %+v", headers)
	}
	if a.selected.PeekLen() != 1 || !a.selected.PeekHas(headers[0].ID) {
		t.Errorf("new header is not the only selected row: %v, header %d", a.selected.PeekKeys(), headers[0].ID)
	}

	// A second section can have the same title; the rows stay distinct.
	if err := tt.Click("Add Section"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(400 * time.Millisecond)
	tt.Type("Agenda")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()

	headers = headersOf(a.entries.Peek())
	if len(headers) != 2 || headers[0].Header != "Agenda" || headers[1].Header != "Agenda" {
		t.Fatalf("headers = %+v", headers)
	}
	if headers[0].ID == headers[1].ID {
		t.Fatalf("equal titles share ID %d", headers[0].ID)
	}
	if n := countText(tt, "Agenda"); n != 2 {
		t.Errorf("list shows %d Agenda rows, want 2", n)
	}

	// The default title also stays unique across repeated Add Section.
	if err := tt.Click("Add Section"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(400 * time.Millisecond)
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if err := tt.Click("Add Section"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(400 * time.Millisecond)
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	headers = headersOf(a.entries.Peek())
	if len(headers) != 4 || headers[2].Header != "New Section" || headers[3].Header != "New Section 2" {
		t.Fatalf("default titles = %+v", headers)
	}
}

func TestRenameHeaderByF2DoubleClickAndSameTitle(t *testing.T) {
	groups := "file_groups:\n  '1':\n    header: Notes\n    files:\n    - a.txt\n  '2':\n    header: Notes\n    files:\n    - b.txt\n"
	a, tt := newFolderTester(t, groups, "a.txt", "b.txt")
	original := headersOf(a.entries.Peek())
	if len(original) != 2 {
		t.Fatalf("setup: %+v", original)
	}

	// Select the first section and rename it with F2.
	if err := tt.Click("Notes"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyF2)
	tt.Type("First")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	headers := headersOf(a.entries.Peek())
	if headers[0].Header != "First" || headers[1].Header != "Notes" {
		t.Fatalf("after F2: %+v", headers)
	}
	if headers[0].ID != original[0].ID || headers[1].ID != original[1].ID {
		t.Errorf("rename changed IDs: %+v", headers)
	}

	// Double-click the second header to edit it.
	r, ok := tt.Find("Notes")
	if !ok {
		t.Fatal("second Notes row not found")
	}
	p := ui.Point{X: r.X + 5, Y: r.Y + r.H/2}
	tt.ClickCount(p, 1)
	tt.ClickCount(p, 2)
	tt.Advance(100 * time.Millisecond)
	if !a.selected.PeekHas(original[1].ID) {
		t.Fatalf("double click selected %v, want %d", a.selected.PeekKeys(), original[1].ID)
	}
	if active, _ := tt.TextInputActive(); !active {
		t.Fatalf("double click did not activate the title input")
	}
	tt.Type("Second")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	headers = headersOf(a.entries.Peek())
	if headers[0].Header != "First" || headers[1].Header != "Second" {
		t.Fatalf("after double click: %+v", headers)
	}

	// Renaming a section to a title another section already uses keeps
	// both rows and changes only the edited one.
	if err := tt.Click("Second"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyF2)
	tt.Type("First")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	headers = headersOf(a.entries.Peek())
	if len(headers) != 2 || headers[0].Header != "First" || headers[1].Header != "First" {
		t.Fatalf("duplicate titles: %+v", headers)
	}
	if headers[0].ID == headers[1].ID {
		t.Fatalf("duplicate titles share ID %d", headers[0].ID)
	}
	if n := countText(tt, "First"); n != 2 {
		t.Errorf("list shows %d First rows, want 2", n)
	}

	// A blank title is rejected and the stored title comes back.
	if err := tt.Click("First"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyF2)
	tt.Type("   ")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	headers = headersOf(a.entries.Peek())
	if headers[0].Header != "First" || headers[1].Header != "First" {
		t.Fatalf("blank rename changed titles: %+v", headers)
	}
	if n := countText(tt, "First"); n != 2 {
		t.Errorf("list shows %d First rows after blank rename, want 2", n)
	}

	// The file on disk has two sections, both with the first occurrence of
	// each file and no duplicates.
	onDisk, err := model.Read(a.folder.Peek())
	if err != nil {
		t.Fatal(err)
	}
	if got := headersOf(onDisk); len(got) != 2 || got[0].Header != "First" || got[1].Header != "First" {
		t.Fatalf("disk headers = %+v", got)
	}
}

func TestAddSectionRevealsAndEditsAtEndOfLongList(t *testing.T) {
	var files []string
	for _, f := range []string{
		"01.txt", "02.txt", "03.txt", "04.txt", "05.txt", "06.txt", "07.txt", "08.txt",
		"09.txt", "10.txt", "11.txt", "12.txt", "13.txt", "14.txt", "15.txt", "16.txt",
		"17.txt", "18.txt", "19.txt", "20.txt", "21.txt", "22.txt", "23.txt", "24.txt",
		"25.txt", "26.txt", "27.txt", "28.txt", "29.txt", "30.txt", "31.txt", "32.txt",
	} {
		files = append(files, f)
	}
	a, tt := newFolderTester(t, "", files...)

	if err := tt.Click("Add Section"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Type("At the end")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()

	entries := a.entries.Peek()
	if len(entries) != len(files)+1 {
		t.Fatalf("got %d entries, want %d", len(entries), len(files)+1)
	}
	last := entries[len(entries)-1]
	if !last.IsHeader || last.Header != "At the end" {
		t.Fatalf("last entry = %+v", last)
	}
	if !tt.HasExactText("At the end") {
		t.Errorf("new header is not visible after adding it: %v", tt.Texts())
	}
}
