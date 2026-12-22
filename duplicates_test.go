package main

import (
	"testing"

	"fileview/internal/model"
)

func TestDuplicateFilesInGroupsAppearOnce(t *testing.T) {
	groups := "file_groups:\n  default:\n    header: ''\n    files:\n    - shared.txt\n  '1':\n    header: One\n    files:\n    - shared.txt\n    - own.txt\n  '2':\n    header: Two\n    files:\n    - own.txt\n    - shared.txt\n"
	a, tt := newFolderTester(t, groups, "shared.txt", "own.txt")
	entries := a.entries.Peek()
	files := map[string]int{}
	for _, e := range entries {
		if !e.IsHeader {
			files[e.File]++
		}
	}
	if len(entries) != 4 || files["shared.txt"] != 1 || files["own.txt"] != 1 {
		t.Fatalf("entries = %+v", entries)
	}
	if n := countText(tt, "shared"); n != 1 {
		t.Errorf("list shows %d shared rows, want 1; texts=%v", n, tt.Texts())
	}
	if n := countText(tt, "own"); n != 1 {
		t.Errorf("list shows %d own rows, want 1; texts=%v", n, tt.Texts())
	}

	// Saving after a change writes each file only once.
	a.save()
	onDisk, err := model.Read(a.folder.Peek())
	if err != nil {
		t.Fatal(err)
	}
	files = map[string]int{}
	for _, e := range onDisk {
		if !e.IsHeader {
			files[e.File]++
		}
	}
	if files["shared.txt"] != 1 || files["own.txt"] != 1 {
		t.Errorf("saved files = %+v", onDisk)
	}
}
