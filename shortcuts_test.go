package main

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestF2EditsHeaderAndEnterOpensFile(t *testing.T) {
	oldMac := isMacOS
	isMacOS = false
	defer func() { isMacOS = oldMac }()
	groups := "file_groups:\n  '1':\n    header: Notes\n    files:\n    - a.txt\n"
	a, tt := newFolderTester(t, groups, "a.txt")
	var opened []string
	a.openPath = func(path string) error {
		opened = append(opened, path)
		return nil
	}
	headers := headersOf(a.entries.Peek())
	if len(headers) != 1 {
		t.Fatalf("setup headers = %+v", headers)
	}

	// Enter on a selected file opens it.
	if err := tt.Click("a"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(opened) != 1 || filepath.Base(opened[0]) != "a.txt" {
		t.Fatalf("Enter on file opened %v", opened)
	}

	// Ctrl/Cmd+O opens the selected file too.
	opened = nil
	tt.Key(ui.Cmd, ui.KeyO)
	tt.Frame()
	if len(opened) != 1 || filepath.Base(opened[0]) != "a.txt" {
		t.Fatalf("Ctrl/Cmd+O opened %v", opened)
	}
	opened = nil

	// Enter on a selected section does not start editing.
	if err := tt.Click("Notes"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.editingHeader.Peek() != 0 {
		t.Fatal("Enter on a section started editing")
	}
	if len(opened) != 0 {
		t.Fatalf("Enter on a section opened %v", opened)
	}

	// F2 starts editing the selected section title.
	tt.Key(0, ui.KeyF2)
	tt.Advance(100 * time.Millisecond)
	if a.editingHeader.Peek() != headers[0].ID {
		t.Fatalf("F2 editing header %d, want %d", a.editingHeader.Peek(), headers[0].ID)
	}
	if active, _ := tt.TextInputActive(); !active {
		t.Fatal("F2 did not focus the title input")
	}
	tt.Type("Renamed")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if got := headersOf(a.entries.Peek()); len(got) != 1 || got[0].Header != "Renamed" {
		t.Fatalf("after F2 rename: %+v", got)
	}
}

func TestEnterEditsTitleOnMac(t *testing.T) {
	oldMac := isMacOS
	isMacOS = true
	defer func() { isMacOS = oldMac }()
	groups := "file_groups:\n  '1':\n    header: Notes\n    files:\n    - a.txt\n"
	a, tt := newFolderTester(t, groups, "a.txt")
	opened := 0
	a.openPath = func(string) error {
		opened++
		return nil
	}
	header := headersOf(a.entries.Peek())[0]

	if err := tt.Click("Notes"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Advance(100 * time.Millisecond)
	if a.editingHeader.Peek() != header.ID {
		t.Fatalf("Enter editing header %d, want %d", a.editingHeader.Peek(), header.ID)
	}
	if opened != 0 {
		t.Fatalf("Enter on a section opened %d files", opened)
	}

	tt.Key(0, ui.KeyEscape)
	tt.Advance(50 * time.Millisecond)
	if err := tt.Click("a"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if opened != 0 {
		t.Fatalf("Enter on a file opened %d files on macOS", opened)
	}
	tt.Key(ui.Cmd, ui.KeyO)
	tt.Frame()
	if opened != 1 {
		t.Fatalf("Cmd+O opened %d files, want 1", opened)
	}
}
