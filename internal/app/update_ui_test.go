package app

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func currentUpdatePhase(a *app) int {
	a.updateMu.Lock()
	defer a.updateMu.Unlock()
	return a.updateInfo.phase
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestLaunchAutomaticallyInstallsAndShowsRestartButton(t *testing.T) {
	a := newApp()
	a.updatesEnabled = func() bool { return true }
	up := &mygo.Update{Version: "1.4.0"}
	a.checkUpdate = func(context.Context) (*mygo.Update, error) { return up, nil }
	installStarted := make(chan struct{})
	finishInstall := make(chan struct{})
	a.installUpdate = func(ctx context.Context, got *mygo.Update) error {
		if got != up {
			t.Errorf("installing %+v, want %+v", got, up)
		}
		close(installStarted)
		<-finishInstall
		return nil
	}
	var relaunchArgs [][]string
	a.relaunch = func(args ...string) { relaunchArgs = append(relaunchArgs, args) }
	tt := ui.NewTester(func() { a.view() }, 700, 500)
	defer tt.Close()
	tt.Frame()

	a.startUpdateCheck()
	select {
	case <-installStarted:
	case <-time.After(time.Second):
		t.Fatal("automatic install did not start")
	}
	tt.Advance(10 * time.Millisecond)
	if _, ok := tt.Find("Restart to update"); ok {
		t.Fatal("restart button is visible while the update is still downloading")
	}
	if err := tt.Click("Restart to update"); err == nil {
		t.Fatal("restart button is clickable while the update is still downloading")
	}

	close(finishInstall)
	waitFor(t, "staged update", func() bool { return currentUpdatePhase(a) == updateReady })
	tt.Advance(10 * time.Millisecond)
	tt.Frame()
	if a.updatePhase.Peek() != updateReady {
		t.Fatalf("phase = %d, want ready", a.updatePhase.Peek())
	}
	if err := tt.Click("Restart to update"); err != nil {
		t.Fatalf("click restart button: %v", err)
	}
	if len(relaunchArgs) != 1 {
		t.Fatalf("relaunch called %d times, want 1", len(relaunchArgs))
	}
	if want := []string{"--screen", "home"}; !slices.Equal(relaunchArgs[0], want) {
		t.Fatalf("relaunch args = %v, want %v", relaunchArgs[0], want)
	}
	// A second click must not start another process.
	a.restartForUpdate()
	if len(relaunchArgs) != 1 {
		t.Fatalf("restarting twice relaunched %d times, want 1", len(relaunchArgs))
	}
	if !a.isRestarting() || a.updatePhase.Peek() != updateRestarting {
		t.Fatalf("after restart: phase %d, restarting %v", a.updatePhase.Peek(), a.isRestarting())
	}
}

func TestUpdateRunsBeforeViewAndShowsWhenWindowOpens(t *testing.T) {
	a := newApp()
	a.updatesEnabled = func() bool { return true }
	up := &mygo.Update{Version: "1.4.0"}
	a.checkUpdate = func(context.Context) (*mygo.Update, error) { return up, nil }
	a.installUpdate = func(context.Context, *mygo.Update) error { return nil }
	a.relaunch = func(...string) { t.Fatal("unexpected relaunch") }

	// No window or ui context exists yet: the whole pipeline still runs.
	a.startUpdateCheck()
	waitFor(t, "update staged before view", func() bool { return currentUpdatePhase(a) == updateReady })

	tt := ui.NewTester(func() { a.view() }, 700, 500)
	defer tt.Close()
	tt.Frame()
	if _, ok := tt.Find("Restart to update"); !ok {
		t.Fatal("staged update is not offered on the first frame")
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
	a.relaunch = func(...string) { t.Fatal("unexpected relaunch") }
	tt := ui.NewTester(func() { a.view() }, 700, 500)
	defer tt.Close()
	tt.Frame()

	a.startUpdateCheck()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("install did not run")
	}
	waitFor(t, "failed install to clear", func() bool {
		return currentUpdatePhase(a) == updateIdle
	})
	tt.Advance(10 * time.Millisecond)
	tt.Frame()
	if a.updatePhase.Peek() != updateIdle || a.availableUpdate.Peek() != nil {
		t.Fatalf("after failure: phase %d update %+v", a.updatePhase.Peek(), a.availableUpdate.Peek())
	}
	if _, ok := tt.Find("Restart to update"); ok {
		t.Fatal("restart button is visible after a failed install")
	}
}

func TestRestartArgsRestoreCurrentLocation(t *testing.T) {
	cases := []struct {
		name   string
		screen string
		folder string
		want   []string
	}{
		{"home", "home", "", []string{"--screen", "home"}},
		{"folder", "folder", `C:\Work`, []string{"--folder", `C:\Work`}},
		{"folder without path", "folder", "", []string{"--screen", "home"}},
		{"profiles", "profiles", "", []string{"--screen", "profiles"}},
		{"profiles with folder", "profiles", `C:\Work`, []string{"--folder", `C:\Work`, "--screen", "profiles"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := &app{
				screen: ui.NewSignal(tc.screen),
				folder: ui.NewSignal(tc.folder),
			}
			if got := a.restartArgs(); !slices.Equal(got, tc.want) {
				t.Fatalf("restart args = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestRestartOnlyOnceWithCurrentFolder(t *testing.T) {
	up := &mygo.Update{Version: "1.4.0"}
	var calls [][]string
	a := &app{
		screen:          ui.NewSignal("folder"),
		folder:          ui.NewSignal(`C:\Work`),
		availableUpdate: ui.NewSignal[*mygo.Update](nil),
		updatePhase:     ui.NewSignal(updateIdle),
		relaunch: func(args ...string) {
			calls = append(calls, append([]string(nil), args...))
		},
	}
	a.updateInfo = updateInfo{phase: updateReady, update: up}
	a.restartForUpdate()
	a.restartForUpdate()
	if len(calls) != 1 {
		t.Fatalf("relaunch called %d times, want 1", len(calls))
	}
	if want := []string{"--folder", `C:\Work`}; !slices.Equal(calls[0], want) {
		t.Fatalf("relaunch args = %v, want %v", calls[0], want)
	}
	if !a.isRestarting() || a.updatePhase.Peek() != updateRestarting {
		t.Fatalf("state after restart: phase %d restarting %v", a.updatePhase.Peek(), a.isRestarting())
	}
}
