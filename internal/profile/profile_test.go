package profile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMatch(t *testing.T) {
	cases := []struct {
		pattern, name string
		want          bool
	}{
		{"*_agenda_*.docx", "2024_agenda_meeting.docx", true},
		{"*_agenda_*.docx", "agenda.docx", false},
		{"minutes_of_*", "minutes_of_2024-01", true},
		{"minutes_of_*", "minutes_of_", true},
		{"*_merged*", "report_merged_final.xlsx", true},
		{"*_merged*", "report_final.xlsx", false},
		{"*msl*.docx", "2024_MSL_Report.docx", true},
		{"*mhc*", "MHC_quarterly.xlsx", true},
		{"Quarterly*.docx", "quarterly report.docx", true},
		{"RTPCS_EOL_*.xlsx", "RTPCS_EOL_2024.xlsx", true},
		{"SupportLog-*.docx", "SupportLog-2024-01.docx", true},
		{"vrms_maintenance_tasklist.*.xlsx", "vrms_maintenance_tasklist.2024.xlsx", true},
		{"*.xlsx", "data.XLSX", true},
		{"a?c", "abc", true},
		{"a?c", "ac", false},
		{"[a-z]eadme.md", "readme.md", true},
		{"[!a-z]eadme.md", "Readme.md", false}, // case-folded r is in [a-z], so negated class fails
		{"", "anything", false},
		{"*", "", true}, // PowerShell -like: * matches the empty string
		{"*.doc", "file.docx", false},
	}
	for _, c := range cases {
		if got := Match(c.pattern, c.name); got != c.want {
			t.Errorf("Match(%q, %q) = %v, want %v", c.pattern, c.name, got, c.want)
		}
	}
}

func TestMatchClass(t *testing.T) {
	if !matchClass("a-z", 'm') {
		t.Error("a-z should match m")
	}
	if matchClass("a-z", 'M') {
		t.Error("a-z should not match M")
	}
	if !matchClass("abc", 'b') {
		t.Error("abc should match b")
	}
}

func TestPreviewFirstMatchWins(t *testing.T) {
	p := &Profile{
		Name: "test",
		Rules: []Rule{
			{Pattern: "*_agenda_*", Header: "Agenda"},
			{Pattern: "*agenda*", Header: "Everything agenda"},
		},
	}
	sections, unmatched := p.Preview([]string{"2024_agenda_a.docx", "notes.txt", "agenda.txt"})
	if len(unmatched) != 1 || unmatched[0] != "notes.txt" {
		t.Errorf("unmatched = %v", unmatched)
	}
	if len(sections) != 2 {
		t.Fatalf("sections = %v", sections)
	}
	if sections[0].Header != "Agenda" || len(sections[0].Files) != 1 {
		t.Errorf("first section = %+v", sections[0])
	}
	if sections[1].Header != "Everything agenda" || len(sections[1].Files) != 1 {
		t.Errorf("second section = %+v", sections[1])
	}
}

func TestPreviewEmptySectionsOmitted(t *testing.T) {
	p := &Profile{Rules: []Rule{
		{Pattern: "a*", Header: "A"},
		{Pattern: "b*", Header: "B"},
	}}
	sections, _ := p.Preview([]string{"banana"})
	if len(sections) != 1 || sections[0].Header != "B" {
		t.Errorf("sections = %+v", sections)
	}
}

func TestApply(t *testing.T) {
	dir := t.TempDir()
	files := []string{"2024_agenda_x.docx", "minutes_of_y.txt", "zzz.txt"}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p := &Profile{Name: "t", Rules: []Rule{
		{Pattern: "*_agenda_*", Header: "Agenda"},
		{Pattern: "minutes_*", Header: "Minutes"},
	}}
	res, err := Apply(p, dir)
	if err != nil {
		t.Fatal(err)
	}
	if res.Sections != 2 || res.Files != 2 {
		t.Errorf("res = %+v", res)
	}
	// Read back the raw YAML and verify layout.
	b, err := os.ReadFile(filepath.Join(dir, "file_groups.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	for _, want := range []string{
		"file_groups:",
		"  default:",
		"    header:",
		"    - zzz.txt",
		"  '1':",
		"    header: Agenda",
		"    - 2024_agenda_x.docx",
		"  '2':",
		"    header: Minutes",
		"    - minutes_of_y.txt",
	} {
		if !contains(got, want) {
			t.Errorf("yaml missing %q\n got: %q", want, got)
		}
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestApplyTreatsSubfoldersAsSections(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "Archive")
	nested := filepath.Join(sub, "2024")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "Empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{
		filepath.Join(root, "a_agenda.docx"),
		filepath.Join(root, "plain.doc"),
		filepath.Join(sub, "b_minutes.txt"),
		filepath.Join(nested, "c.txt"),
	} {
		if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p := &Profile{Rules: []Rule{
		{Pattern: "*_agenda*", Header: "Agenda"},
		{Pattern: "*minutes*", Header: "Minutes"},
	}}

	preview, err := p.PreviewFolder(root)
	if err != nil {
		t.Fatal(err)
	}
	wantHeaders := []string{"Agenda", "Archive"}
	if len(preview.Sections) != len(wantHeaders) {
		t.Fatalf("preview sections = %+v", preview.Sections)
	}
	for i, h := range wantHeaders {
		if preview.Sections[i].Header != h {
			t.Errorf("preview section %d = %q, want %q", i, preview.Sections[i].Header, h)
		}
	}
	wantSub := []string{"Archive/2024/c.txt", "Archive/b_minutes.txt"}
	if got := preview.Sections[1].Files; len(got) != len(wantSub) || got[0] != wantSub[0] || got[1] != wantSub[1] {
		t.Errorf("subfolder files = %v, want %v", got, wantSub)
	}
	if len(preview.Unmatched) != 1 || preview.Unmatched[0] != "plain.doc" {
		t.Errorf("unmatched = %v", preview.Unmatched)
	}

	res, err := Apply(p, root)
	if err != nil {
		t.Fatal(err)
	}
	if res.Sections != 2 || res.Files != 3 {
		t.Errorf("res = %+v", res)
	}
	if _, err := os.Stat(filepath.Join(sub, "file_groups.yaml")); err == nil {
		t.Error("applying wrote a separate file_groups.yaml inside the subfolder")
	}

	b, err := os.ReadFile(filepath.Join(root, "file_groups.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	for _, want := range []string{
		"header: Agenda",
		"- a_agenda.docx",
		"header: Archive",
		"- Archive/2024/c.txt",
		"- Archive/b_minutes.txt",
	} {
		if !contains(got, want) {
			t.Errorf("yaml missing %q\n got: %q", want, got)
		}
	}
	if contains(got, "header: Minutes") {
		t.Errorf("subfolder files were matched by rules instead of using the folder as a section: %q", got)
	}
}
