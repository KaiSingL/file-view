package app

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"

	"fileview/internal/profile"
)

func TestProfileEditorFitsShortWindow(t *testing.T) {
	a := newApp()
	a.updatesEnabled = func() bool { return false }
	p := &profile.Profile{Name: "Test"}
	for i := range 12 {
		p.Rules = append(p.Rules, profile.Rule{
			Pattern: fmt.Sprintf("*rule_%d_*.docx", i),
			Header:  fmt.Sprintf("Section %d", i),
		})
	}
	a.editProfile(p)
	tt := ui.NewTester(func() { a.view() }, 600, 400)
	defer tt.Close()
	tt.Frame()

	if _, ok := tt.Find("Save"); !ok {
		t.Fatal("Save is not visible at the minimum window height")
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatalf("Cancel is not reachable: %v", err)
	}
	tt.Frame()
	if a.editing.Peek() != nil {
		t.Fatal("Cancel did not close the profile editor")
	}
}
