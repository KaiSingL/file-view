package app

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestLaunchUpdateCheckRunsOnce(t *testing.T) {
	a := newApp()
	var calls atomic.Int32
	release := make(chan struct{})
	want := &mygo.Update{Version: "1.3.0"}
	a.updatesEnabled = func() bool { return true }
	a.checkUpdate = func(ctx context.Context) (*mygo.Update, error) {
		calls.Add(1)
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
		if a.availableUpdate.Peek() != nil {
			break
		}
		tt.Advance(10 * time.Millisecond)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("update check ran %d times, want 1", got)
	}
	if got := a.availableUpdate.Peek(); got != want {
		t.Fatalf("update signal = %+v, want %+v", got, want)
	}
}

func TestUpdateDownloadPromptsAndClearsOnLater(t *testing.T) {
	a := newApp()
	a.updatesEnabled = func() bool { return false }
	tt := ui.NewTester(func() { a.view() }, 700, 500)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("Update available"); err == nil {
		t.Fatal("update button is clickable without a newer release")
	}

	up := &mygo.Update{Version: "1.3.0"}
	a.availableUpdate.Set(up)
	tt.Frame()
	started := make(chan struct{})
	release := make(chan struct{})
	a.installUpdate = func(ctx context.Context, got *mygo.Update, progress func(int64, int64)) error {
		if got != up {
			t.Errorf("installing %+v, want %+v", got, up)
		}
		close(started)
		progress(25, 100)
		<-release
		progress(100, 100)
		return nil
	}
	if err := tt.Click("Update available"); err != nil {
		t.Fatalf("click update button: %v", err)
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("download did not start")
	}
	tt.Advance(20 * time.Millisecond)
	if a.updatePhase.Peek() != updateDownloading || a.updateProgress.Peek() != 25 {
		t.Fatalf("during download: phase %d progress %d", a.updatePhase.Peek(), a.updateProgress.Peek())
	}
	if !tt.HasExactText("25%") {
		t.Fatalf("download progress is not shown on the button: %v", tt.Texts())
	}
	close(release)
	for range 20 {
		if a.updatePrompt.Peek() != nil {
			break
		}
		tt.Advance(10 * time.Millisecond)
	}
	tt.Frame()
	if st := a.updatePrompt.Peek(); st == nil || st.version != "1.3.0" {
		t.Fatalf("update prompt = %+v", st)
	}
	if a.updatePhase.Peek() != updateReady {
		t.Fatalf("phase = %d, want ready", a.updatePhase.Peek())
	}
	if err := tt.Click("Later"); err != nil {
		t.Fatalf("click Later: %v", err)
	}
	tt.Frame()
	if a.updatePrompt.Peek() != nil || a.availableUpdate.Peek() != nil || a.updatePhase.Peek() != updateIdle {
		t.Fatalf("after Later: prompt %v update %v phase %d", a.updatePrompt.Peek(), a.availableUpdate.Peek(), a.updatePhase.Peek())
	}
}

func TestUpdateRestartAndFailure(t *testing.T) {
	a := newApp()
	a.updatesEnabled = func() bool { return false }
	relaunched := 0
	a.relaunch = func() { relaunched++ }
	tt := ui.NewTester(func() { a.view() }, 700, 500)
	defer tt.Close()
	tt.Frame()

	up := &mygo.Update{Version: "1.3.0"}
	a.availableUpdate.Set(up)
	a.updatePrompt.Set(&updatePromptState{version: "1.3.0"})
	tt.Frame()
	if err := tt.Click("Restart Now"); err != nil {
		t.Fatalf("click Restart Now: %v", err)
	}
	if relaunched != 1 {
		t.Fatalf("relaunch called %d times, want 1", relaunched)
	}

	// Dismiss the prompt, then exercise a failed install.
	a.updatePrompt.Set(nil)
	tt.Frame()
	a.availableUpdate.Set(up)
	tt.Frame()
	a.installUpdate = func(context.Context, *mygo.Update, func(int64, int64)) error {
		return errors.New("network unavailable")
	}
	if err := tt.Click("Update available"); err != nil {
		t.Fatalf("click update button: %v", err)
	}
	for range 20 {
		if a.updatePrompt.Peek() != nil {
			break
		}
		tt.Advance(10 * time.Millisecond)
	}
	tt.Frame()
	if st := a.updatePrompt.Peek(); st == nil || st.errText == "" {
		t.Fatalf("failure prompt = %+v", st)
	}
	if err := tt.Click("Close"); err != nil {
		t.Fatalf("click Close: %v", err)
	}
	tt.Frame()
	if a.updatePrompt.Peek() != nil || a.updatePhase.Peek() != updateIdle {
		t.Fatalf("after Close: prompt %v phase %d", a.updatePrompt.Peek(), a.updatePhase.Peek())
	}
}
