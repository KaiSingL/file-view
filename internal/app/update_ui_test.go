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

func TestLaunchAutomaticallyInstallsAndShowsRestartButton(t *testing.T) {
	a := newApp()
	a.updatesEnabled = func() bool { return true }
	up := &mygo.Update{Version: "1.4.0"}
	checkRelease := make(chan struct{})
	var checks, installs atomic.Int32
	a.checkUpdate = func(context.Context) (*mygo.Update, error) {
		checks.Add(1)
		<-checkRelease
		return up, nil
	}
	installStarted := make(chan struct{})
	finishInstall := make(chan struct{})
	a.installUpdate = func(ctx context.Context, got *mygo.Update) error {
		if got != up {
			t.Errorf("installing %+v, want %+v", got, up)
		}
		installs.Add(1)
		close(installStarted)
		<-finishInstall
		return nil
	}
	relaunched := 0
	a.relaunch = func() { relaunched++ }
	tt := ui.NewTester(func() { a.view() }, 700, 500)
	defer tt.Close()
	tt.Frame()

	a.startUpdateCheck()
	close(checkRelease)
	started := false
	for range 50 {
		select {
		case <-installStarted:
			started = true
		default:
			tt.Advance(10 * time.Millisecond)
			time.Sleep(time.Millisecond)
		}
		if started {
			break
		}
	}
	if !started {
		t.Fatal("automatic install did not start")
	}
	if got := checks.Load(); got != 1 {
		t.Fatalf("update check ran %d times, want 1", got)
	}
	if got := installs.Load(); got != 1 {
		t.Fatalf("install ran %d times, want 1", got)
	}
	tt.Advance(10 * time.Millisecond)
	if _, ok := tt.Find("Restart to update"); ok {
		t.Fatal("restart button is visible while the update is still downloading")
	}
	if err := tt.Click("Restart to update"); err == nil {
		t.Fatal("restart button is clickable while the update is still downloading")
	}

	close(finishInstall)
	for range 20 {
		if a.updatePhase.Peek() == updateReady {
			break
		}
		tt.Advance(10 * time.Millisecond)
	}
	tt.Frame()
	if a.updatePhase.Peek() != updateReady {
		t.Fatalf("phase = %d, want ready", a.updatePhase.Peek())
	}
	if err := tt.Click("Restart to update"); err != nil {
		t.Fatalf("click restart button: %v", err)
	}
	if relaunched != 1 {
		t.Fatalf("relaunch called %d times, want 1", relaunched)
	}
}

func TestUpdateInstallFailureStaysHidden(t *testing.T) {
	a := newApp()
	a.updatesEnabled = func() bool { return true }
	up := &mygo.Update{Version: "1.4.0"}
	a.checkUpdate = func(context.Context) (*mygo.Update, error) { return up, nil }
	done := make(chan struct{})
	a.installUpdate = func(context.Context, *mygo.Update) error {
		close(done)
		return errors.New("network unavailable")
	}
	tt := ui.NewTester(func() { a.view() }, 700, 500)
	defer tt.Close()
	tt.Frame()
	ran := false
	for range 50 {
		select {
		case <-done:
			ran = true
		default:
			tt.Advance(10 * time.Millisecond)
			time.Sleep(time.Millisecond)
		}
		if ran {
			break
		}
	}
	if !ran {
		t.Fatal("install did not run")
	}
	for range 20 {
		tt.Advance(10 * time.Millisecond)
		if a.updatePhase.Peek() == updateIdle {
			break
		}
	}
	tt.Frame()
	if a.updatePhase.Peek() != updateIdle || a.availableUpdate.Peek() != nil {
		t.Fatalf("after failure: phase %d update %+v", a.updatePhase.Peek(), a.availableUpdate.Peek())
	}
	if _, ok := tt.Find("Restart to update"); ok {
		t.Fatal("restart button is visible after a failed install")
	}
}
