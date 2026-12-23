package main

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"fileview/internal/update"
)

func TestLaunchUpdateCheckRunsOnce(t *testing.T) {
	old := mygo.App.Version()
	mygo.App.SetVersion("1.1.0")
	defer mygo.App.SetVersion(old)

	a := newApp()
	var calls atomic.Int32
	release := make(chan struct{})
	want := &update.Release{Tag: "v1.2.0", Version: "1.2.0", URL: "https://github.com/KaiSingL/file_explorer/releases/tag/v1.2.0"}
	a.checkUpdate = func(ctx context.Context, current string) (*update.Release, error) {
		calls.Add(1)
		if current != "1.1.0" {
			t.Errorf("current version = %q", current)
		}
		<-release
		return want, nil
	}
	tt := ui.NewTester(func() {
		a.uiCtx = ui.Current()
		ui.Box()
	}, 200, 100)
	defer tt.Close()

	a.startUpdateCheck()
	a.startUpdateCheck()
	close(release)
	for range 20 {
		if a.updateRelease.Peek() != nil {
			break
		}
		tt.Advance(10 * time.Millisecond)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("update check ran %d times, want 1", got)
	}
	if got := a.updateRelease.Peek(); got != want {
		t.Fatalf("update signal = %+v, want %+v", got, want)
	}
}

func TestUpdateButtonShowsAndOpensRelease(t *testing.T) {
	a := newApp()
	a.checkUpdate = func(context.Context, string) (*update.Release, error) { return nil, nil }
	opened := ""
	a.openExternal = func(u string) error {
		opened = u
		return nil
	}
	tt := ui.NewTester(func() { a.view() }, 700, 500)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("Update available"); err == nil {
		t.Fatal("update button is clickable without a newer release")
	}

	rel := &update.Release{Tag: "v1.2.0", Version: "1.2.0", URL: "https://github.com/KaiSingL/file_explorer/releases/tag/v1.2.0"}
	a.updateRelease.Set(rel)
	tt.Frame()
	if err := tt.Click("Update available"); err != nil {
		t.Fatalf("click update button: %v", err)
	}
	if opened != rel.URL {
		t.Fatalf("opened %q, want %q", opened, rel.URL)
	}
}
