package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"fileview/internal/model"
)

func TestCtrlNAddsSection(t *testing.T) {
	a, tt := newFolderTester(t, "", "one.txt")
	tt.Key(ui.Cmd, ui.KeyN)
	tt.Advance(100 * time.Millisecond)
	headers := headersOf(a.entries.Peek())
	if len(headers) != 1 {
		t.Fatalf("Ctrl+N added %d sections, want 1", len(headers))
	}
}

func TestMultiSelectAndAltArrowsMoveSelection(t *testing.T) {
	groups := "file_groups:\n  '1':\n    header: H1\n    files:\n    - a.txt\n    - b.txt\n    - c.txt\n  '2':\n    header: H2\n    files:\n    - d.txt\n"
	a, tt := newFolderTester(t, groups, "a.txt", "b.txt", "c.txt", "d.txt")

	if err := tt.Click("a"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Shift, ui.KeyDown)
	tt.Key(ui.Shift, ui.KeyDown)
	if got := a.selected.PeekLen(); got != 3 {
		t.Fatalf("Shift+Down selected %d rows, want 3: %v", got, a.selected.PeekKeys())
	}

	tt.HoldModifiers(ui.Ctrl)
	if err := tt.Click("d"); err != nil {
		t.Fatal(err)
	}
	tt.HoldModifiers(0)
	if got := a.selected.PeekLen(); got != 4 {
		t.Fatalf("Ctrl+click selected %d rows, want 4: %v", got, a.selected.PeekKeys())
	}

	// Moving up anchors on the highest selected row: the group lands before
	// H1 while the unselected rows keep their order.
	tt.Key(ui.Alt, ui.KeyUp)
	assertEntryOrder(t, a.entries.Peek(), "a.txt", "b.txt", "c.txt", "d.txt", "H1", "H2")
	if a.selected.PeekLen() != 4 {
		t.Fatalf("selection lost after Alt+Up: %v", a.selected.PeekKeys())
	}

	// Moving down anchors on the lowest selected row: the group passes H1
	// as a block and stops before H2.
	tt.Key(ui.Alt, ui.KeyDown)
	assertEntryOrder(t, a.entries.Peek(), "H1", "a.txt", "b.txt", "c.txt", "d.txt", "H2")

	// Clicking blank space outside the rows clears the selection.
	tt.ClickAt(ui.Point{X: 300, Y: 340})
	if got := a.selected.PeekLen(); got != 0 {
		t.Fatalf("clicking outside the rows left %d selected: %v", got, a.selected.PeekKeys())
	}
}

func assertEntryOrder(t *testing.T, entries []model.Entry, want ...string) {
	t.Helper()
	if len(entries) != len(want) {
		t.Fatalf("got %d entries, want %d: %+v", len(entries), len(want), entries)
	}
	for i, w := range want {
		got := entries[i].File
		if entries[i].IsHeader {
			got = entries[i].Header
		}
		if got != w {
			t.Errorf("entry %d = %q, want %q (all: %+v)", i, got, w, entries)
		}
	}
}
