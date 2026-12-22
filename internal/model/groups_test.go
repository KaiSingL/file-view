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
		if got[i].IsHeader != entries[i].IsHeader || got[i].Header != entries[i].Header || got[i].File != entries[i].File {
			t.Errorf("entry %d: got %+v want %+v", i, got[i], entries[i])
		}
	}
	assertUniqueIDs(t, got)
}

func assertUniqueIDs(t *testing.T, entries []Entry) {
	t.Helper()
	seen := map[int]bool{}
	for i, e := range entries {
		if e.ID == 0 {
			t.Errorf("entry %d has no ID: %+v", i, e)
		}
		if seen[e.ID] {
			t.Errorf("entry %d repeats ID %d: %+v", i, e.ID, entries)
		}
		seen[e.ID] = true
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
		if got[i].IsHeader != want[i].IsHeader || got[i].Header != want[i].Header || got[i].File != want[i].File {
			t.Errorf("entry %d: got %+v want %+v", i, got[i], want[i])
		}
	}
	assertUniqueIDs(t, got)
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
	headerID, keepID := NextEntryID(), NextEntryID()
	entries := []Entry{
		{ID: headerID, IsHeader: true, Header: "H"},
		{File: "gone.txt"},
		{ID: keepID, File: "keep.txt"},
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
	if got[1].ID != headerID || got[2].ID != keepID {
		t.Errorf("existing IDs changed: got %+v", got)
	}
	assertUniqueIDs(t, got)
}

func TestReadKeepsEqualTitlesAsDistinctRows(t *testing.T) {
	yml := "file_groups:\n  '1':\n    header: Notes\n    files:\n    - a.txt\n  '2':\n    header: Notes\n    files:\n    - b.txt\n"
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, GroupsFile), []byte(yml), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	var headers []Entry
	for _, e := range got {
		if e.IsHeader {
			headers = append(headers, e)
		}
	}
	if len(headers) != 2 || headers[0].Header != "Notes" || headers[1].Header != "Notes" {
		t.Fatalf("headers = %+v", headers)
	}
	if headers[0].ID == headers[1].ID {
		t.Fatalf("equal titles share ID %d", headers[0].ID)
	}
	assertUniqueIDs(t, got)
}

func TestReadRemovesDuplicateFiles(t *testing.T) {
	yml := "file_groups:\n  default:\n    header: ''\n    files:\n    - once.txt\n    - shared.txt\n  '1':\n    header: H\n    files:\n    - shared.txt\n    - twice.txt\n    - twice.txt\n"
	dir := t.TempDir()
	for _, f := range []string{"once.txt", "shared.txt", "twice.txt"} {
		write(t, dir, f)
	}
	if err := os.WriteFile(filepath.Join(dir, GroupsFile), []byte(yml), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, e := range got {
		if !e.IsHeader {
			files = append(files, e.File)
		}
	}
	want := []string{"once.txt", "shared.txt", "twice.txt"}
	if len(files) != len(want) {
		t.Fatalf("files = %v, want %v", files, want)
	}
	for i := range want {
		if files[i] != want[i] {
			t.Errorf("file %d = %q, want %q", i, files[i], want[i])
		}
	}
	assertUniqueIDs(t, got)
}

func TestReconcileRemovesDuplicateFiles(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "a.txt", "b.txt")
	entries := []Entry{
		{ID: NextEntryID(), IsHeader: true, Header: "One"},
		{ID: NextEntryID(), File: "a.txt"},
		{ID: NextEntryID(), IsHeader: true, Header: "Two"},
		{ID: NextEntryID(), File: "a.txt"},
		{ID: NextEntryID(), File: "b.txt"},
	}
	got := Reconcile(entries, dir)
	if len(got) != 4 {
		t.Fatalf("got %+v", got)
	}
	if got[1].File != "a.txt" || got[2].Header != "Two" || got[3].File != "b.txt" {
		t.Errorf("got %+v", got)
	}
	assertUniqueIDs(t, got)
}

func TestReconcileKeepsNestedSectionFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "Archive"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "root.txt", filepath.Join("Archive", "nested.txt"))
	headerID, fileID := NextEntryID(), NextEntryID()
	entries := []Entry{
		{ID: headerID, IsHeader: true, Header: "Archive"},
		{ID: fileID, File: "Archive/nested.txt"},
	}
	got := Reconcile(entries, dir)
	if len(got) != 3 {
		t.Fatalf("got %+v", got)
	}
	// The new root file goes to the default group before the first header;
	// the nested file stays under its folder's section with the same ID.
	if got[0].File != "root.txt" || got[1].Header != "Archive" || got[1].ID != headerID || got[2].File != "Archive/nested.txt" || got[2].ID != fileID {
		t.Errorf("got %+v", got)
	}
	assertUniqueIDs(t, got)
}

func TestWriteDropsDuplicateFiles(t *testing.T) {
	entries := []Entry{
		{IsHeader: true, Header: "One"},
		{File: "a.txt"},
		{IsHeader: true, Header: "Two"},
		{File: "a.txt"},
		{File: "b.txt"},
	}
	fg := FileFromEntries(entries)
	if got := fg.Groups["1"].Files; len(got) != 1 || got[0] != "a.txt" {
		t.Errorf("section 1 files = %v", got)
	}
	if got := fg.Groups["2"].Files; len(got) != 1 || got[0] != "b.txt" {
		t.Errorf("section 2 files = %v", got)
	}
}
