package model

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, dir string, files ...string) {
	t.Helper()
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRoundTrip(t *testing.T) {
	dir := t.TempDir()
	entries := []Entry{
		{File: "untitled.txt"},
		{IsHeader: true, Header: "Agenda"},
		{File: "a_agenda.docx"},
		{IsHeader: true, Header: "Minutes"},
		{File: "minutes.txt"},
	}
	if err := Write(dir, entries); err != nil {
		t.Fatal(err)
	}
	got, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(entries) {
		t.Fatalf("got %d entries, want %d", len(got), len(entries))
	}
	for i := range entries {
		if got[i] != entries[i] {
			t.Errorf("entry %d: got %+v want %+v", i, got[i], entries[i])
		}
	}
}

func TestReadPScriptFormat(t *testing.T) {
	// Exactly what the PowerShell scripts write.
	yml := "file_groups:\n  '1':\n    header: Agenda\n    files:\n    - a.docx\n  '2':\n    header: Minutes\n    files:\n    - b.txt\n"
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, GroupsFile), []byte(yml), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []Entry{
		{IsHeader: true, Header: "Agenda"},
		{File: "a.docx"},
		{IsHeader: true, Header: "Minutes"},
		{File: "b.txt"},
	}
	if len(got) != 4 {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("entry %d: got %+v want %+v", i, got[i], want[i])
		}
	}
}

func TestReadMissingYamlListsFiles(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "b.txt", "a.txt")
	got, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].File != "a.txt" || got[1].File != "b.txt" {
		t.Errorf("got %+v", got)
	}
}

func TestReconcile(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "keep.txt", "gone.txt")
	entries := []Entry{
		{IsHeader: true, Header: "H"},
		{File: "gone.txt"},
		{File: "keep.txt"},
	}
	os.Remove(filepath.Join(dir, "gone.txt"))
	write(t, dir, "new.txt")
	got := Reconcile(entries, dir)
	if len(got) != 3 {
		t.Fatalf("got %+v", got)
	}
	if got[0].File != "new.txt" || got[1].Header != "H" || got[2].File != "keep.txt" {
		t.Errorf("got %+v", got)
	}
}
