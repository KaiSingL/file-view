package app

import (
	"context"
	"flag"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"fileview/internal/model"
	"fileview/internal/profile"
)

func Run() {
	capture := flag.String("capture", "", "write a PNG of the window to this path once it shows, then quit")
	screen := flag.String("screen", "", "start on this screen: home, folder or profiles (with -folder)")
	folder := flag.String("folder", "", "folder to open at start")
	flag.Parse()
	mygo.App.SetName(profile.AppName)
	app := newApp()
	// Start the signed update check before the window exists so checking and
	// staging overlap app startup instead of waiting for the first frame.
	app.startUpdateCheck()
	mygo.App.WhenReady(func() {
		mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
			{Role: mygo.RoleAppMenu},
			{Role: mygo.RoleEditMenu},
			{Role: mygo.RoleWindowMenu},
		}))
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:          "File View",
			Width:          720,
			Height:         560,
			MinWidth:       600,
			MinHeight:      400,
			StateKey:       "main",
			TitleBarStyle:  mygo.TitleBarHidden,
			TitleBarHeight: 40,
			Content:        ui.View(app.view),
		})
		// Relaunch hands foreground rights on before the quit sequence runs;
		// hide the old window there so a restart does not linger on screen.
		mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
			if app.isRestarting() {
				win.Hide()
			}
		})
		if *folder != "" {
			app.openFolder(*folder)
		}
		if *screen == "editor" {
			if len(app.store.Profiles) > 0 {
				app.editProfile(&app.store.Profiles[0])
			} else {
				app.editProfile(nil)
			}
		} else if *screen == "apply" {
			if app.folder.Get() != "" && len(app.store.Profiles) > 0 {
				name := app.store.Profiles[0].Name
				app.applying.Set(&applyState{profileName: name, preview: app.applyPreview(name)})
			}
		} else if *screen != "" {
			app.screen.Set(*screen)
		}
		if *capture != "" {
			go func() {
				time.Sleep(2500 * time.Millisecond)
				if png, err := win.CapturePage(); err == nil {
					os.WriteFile(*capture, png, 0o644)
				} else {
					log.Print(err)
				}
				mygo.App.Quit()
			}()
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// app is the application state: the loaded folder, its entries, and the
// profile store.
type app struct {
	store   *profile.Store
	folder  *ui.Signal[string]
	entries *ui.Signal[[]model.Entry]
	// selected is the set of chosen entry IDs in the folder list.
	selected *ui.Set[int]
	// entriesListEl is the current folder list, used to start inline edits.
	entriesListEl *ui.ListElement[model.Entry, int]
	// editingHeader is the ID of the section whose title is being edited, 0 for none.
	editingHeader *ui.Signal[int]
	// headerDraft holds the title typed while a section is edited.
	headerDraft *ui.Signal[string]
	// screen is "home", "folder" or "profiles".
	screen *ui.Signal[string]
	// editing is the profile being edited, nil when none.
	editing *ui.Signal[*profile.Profile]
	// editingOrigin is the store name of the profile being edited, "" for new.
	editingOrigin string
	// applying is the apply dialog's state, nil when closed.
	applying *ui.Signal[*applyState]
	// availableUpdate is the signed MyGo update staged at launch, nil for none.
	availableUpdate *ui.Signal[*mygo.Update]
	// updatePhase is the UI-facing updateIdle, updateDownloading, updateReady
	// or updateRestarting state.
	updatePhase *ui.Signal[int]
	// updateOnce makes the launch check run at most once.
	updateOnce sync.Once
	// updateInfo is the updater's thread-safe truth; updatePhase mirrors it on
	// the main thread.
	updateMu   sync.Mutex
	updateInfo updateInfo
	// These hooks are replaceable in tests.
	updatesEnabled func() bool
	checkUpdate    func(context.Context) (*mygo.Update, error)
	installUpdate  func(context.Context, *mygo.Update) error
	relaunch       func(...string)
	openPath       func(string) error
	// watch cancels the folder watcher.
	watch context.CancelFunc
	// uiMu guards uiCtx, which the view sets and background update work only
	// reads to schedule a main-thread refresh.
	uiMu  sync.Mutex
	uiCtx *ui.Context
	// backStack is the trail of screens before the current one.
	backStack []string
}

// showScreen switches to screen s, remembering the current one for Back.
func (a *app) showScreen(s string) {
	if a.screen.Get() != s {
		a.backStack = append(a.backStack, a.screen.Get())
	}
	a.screen.Set(s)
}

// goBack returns to the last screen shown, or home.
func (a *app) goBack() {
	if n := len(a.backStack); n > 0 {
		prev := a.backStack[n-1]
		a.backStack = a.backStack[:n-1]
		if prev == "folder" && a.folder.Get() == "" {
			// Folder was closed; can't return there.
			a.screen.Set("home")
			return
		}
		a.screen.Set(prev)
		return
	}
	a.screen.Set("home")
}

const (
	updateIdle = iota
	updateDownloading
	updateReady
	updateRestarting
)

// updateInfo is the updater's state shared between the background pipeline
// and the UI thread.
type updateInfo struct {
	phase  int
	update *mygo.Update
}

func newApp() *app {
	store, err := profile.Load(profile.DefaultPath())
	if err != nil {
		log.Printf("profiles: %v", err)
	}
	return &app{
		store:           store,
		folder:          ui.NewSignal(""),
		entries:         ui.NewSignalFunc([]model.Entry{}, entriesEqual),
		selected:        ui.NewSet[int](),
		editingHeader:   ui.NewSignal(0),
		headerDraft:     ui.NewSignal(""),
		screen:          ui.NewSignal("home"),
		editing:         ui.NewSignal[*profile.Profile](nil),
		applying:        ui.NewSignal[*applyState](nil),
		availableUpdate: ui.NewSignal[*mygo.Update](nil),
		updatePhase:     ui.NewSignal(updateIdle),
		updatesEnabled:  mygo.Updater.Enabled,
		checkUpdate:     mygo.Updater.Check,
		installUpdate: func(ctx context.Context, up *mygo.Update) error {
			return up.Install(ctx, nil)
		},
		relaunch: func(args ...string) { mygo.App.Relaunch(args...) },
		openPath: mygo.Shell.OpenPath,
	}
}

// startUpdateCheck asks MyGo's signed updater once per launch and, when a
// newer version exists, downloads and stages it in the same background
// pipeline. It does not wait for the window or the UI thread. The update
// button appears once staging succeeds.
func (a *app) startUpdateCheck() {
	a.updateOnce.Do(func() {
		if a.updatesEnabled == nil || !a.updatesEnabled() || a.checkUpdate == nil || a.installUpdate == nil {
			return
		}
		check, install := a.checkUpdate, a.installUpdate
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			up, err := check(ctx)
			cancel()
			if err != nil || up == nil {
				return
			}
			a.updateMu.Lock()
			if a.updateInfo.phase != updateIdle {
				a.updateMu.Unlock()
				return
			}
			a.updateInfo.phase = updateDownloading
			a.updateInfo.update = up
			a.updateMu.Unlock()
			a.notifyUpdate()

			ctx, cancel = context.WithTimeout(context.Background(), 5*time.Minute)
			err = install(ctx, up)
			cancel()
			a.updateMu.Lock()
			if a.updateInfo.phase == updateDownloading {
				if err != nil {
					a.updateInfo.phase = updateIdle
					a.updateInfo.update = nil
				} else {
					a.updateInfo.phase = updateReady
					a.updateInfo.update = up
				}
			}
			a.updateMu.Unlock()
			a.notifyUpdate()
		}()
	})
}

// notifyUpdate refreshes the UI signals on the main thread once the view
// exists. Before that, the view reads the state itself when it first runs.
func (a *app) notifyUpdate() {
	a.uiMu.Lock()
	c := a.uiCtx
	a.uiMu.Unlock()
	if c != nil {
		c.After(0, a.refreshUpdateSignals)
	}
}

// refreshUpdateSignals mirrors updateInfo into the reactive signals. Main
// thread only.
func (a *app) refreshUpdateSignals() {
	a.updateMu.Lock()
	phase, up := a.updateInfo.phase, a.updateInfo.update
	a.updateMu.Unlock()
	a.availableUpdate.Set(up)
	a.updatePhase.Set(phase)
}

// restartArgs builds the launch arguments that put the upgraded process back
// where the user was. Modals are intentionally not restored.
func (a *app) restartArgs() []string {
	screen := a.screen.Get()
	folder := a.folder.Get()
	switch screen {
	case "folder":
		if folder != "" {
			return []string{"--folder", folder}
		}
	case "profiles":
		if folder != "" {
			return []string{"--folder", folder, "--screen", "profiles"}
		}
		return []string{"--screen", "profiles"}
	}
	return []string{"--screen", "home"}
}

// isRestarting reports whether an update restart is under way, so quit hooks
// can hide the old window as soon as foreground rights have been handed on.
func (a *app) isRestarting() bool {
	a.updateMu.Lock()
	defer a.updateMu.Unlock()
	return a.updateInfo.phase == updateRestarting
}

// restartForUpdate switches to the restarting state once, then relaunches
// into the staged version with the user's current location. The running app
// is already replaced on disk; even without restarting, the next launch uses it.
func (a *app) restartForUpdate() {
	relaunch := a.relaunch
	if relaunch == nil {
		return
	}
	a.updateMu.Lock()
	if a.updateInfo.phase != updateReady {
		a.updateMu.Unlock()
		return
	}
	a.updateInfo.phase = updateRestarting
	a.updateMu.Unlock()
	a.refreshUpdateSignals()
	relaunch(a.restartArgs()...)
}

var (
	page       = s.Of(s.Direction(s.Vertical), s.Width(s.Fill), s.Height(s.Fill))
	titleStyle = s.Of(s.FontSize(20), s.FontWeight(s.Bold))
	muted      = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	toolbarBtn = s.Of(s.MinWidth(30), s.NoShrink(true))
	updateBtn  = s.Of(
		s.Width(30), s.Height(30), s.MinWidth(30), s.Padding(0), s.Radius(8), s.NoShrink(true),
		s.BorderWidth(0), s.Align(s.Center), s.Justify(s.Center),
		s.Background(s.Hex("#ede9fe")), s.Hover(s.Background(s.Hex("#ddd6fe"))),
		s.TextColor(s.Hex("#5b21b6")),
	)
	// modalPanel gives every dialog the same width and a fixed top below the
	// title bar, growing downward as the window gets taller.
	modalPanel = s.Of(
		s.Width(560), s.Height(s.Percent(100)), s.MaxHeight(s.Percent(100)), s.MinHeight(0),
		s.Margin(28, 0, 0, 0), s.Padding(24),
	)
)

// Theme colors: warm paper background with a slate accent.
var (
	bgColor      = s.Hex("#f6f3ec")
	contentColor = s.Hex("#fdfaf4")
	bgDark       = s.Hex("#1f1d1a")
	accentColor  = s.Hex("#4e5660")
)

// themed returns the window's theme for dark, with the app's background
// and accent.
func themed(dark bool) *ui.Theme {
	t := ui.LightTheme()
	if dark {
		t = ui.DarkTheme()
		t.Background = bgDark
	} else {
		t.Background = bgColor
		t.Surface = contentColor
	}
	return t.WithAccent(accentColor)
}

// view is the window's root view: a custom title bar drawn under the
// system window controls, and the screen switch below it.
func (a *app) view() {
	c := ui.Current()
	a.uiMu.Lock()
	a.uiCtx = c
	a.uiMu.Unlock()
	a.refreshUpdateSignals()
	c.SetThemes(themed(false), themed(true))
	ui.Shortcut(ui.Cmd, ui.KeyBackspace, func() { a.goHome() })
	ui.Column().Style(page).Children(func() {
		c := ui.Current()
		bar := c.TitleBar()
		ui.Row().DragWindow().Style(s.Dynamic(func() s.Attr {
			b := bar.Get()
			return s.Of(s.Height(maxF(b.Height, 40)), s.Padding(0, b.Right+12, 0, b.Left+12), s.Align(s.Center), s.Gap(8))
		})).Children(func() {
			ui.Show(func() bool { return a.screen.Get() != "home" }, func() {
				iconBtnPlain(icBack, "Back", func() { a.goBack() })
			}, nil)
			ui.Text(func() string {
				switch a.screen.Get() {
				case "folder":
					if a.folder.Get() == "" {
						return "File View"
					}
					return filepath.Base(a.folder.Get())
				case "profiles":
					return "Profiles"
				default:
					return "File View"
				}
			}).Style(titleStyle)
			// Pushes the update and profiles buttons to the right end of the bar.
			ui.Box().Style(s.Grow(1))
			ui.Show(func() bool {
				p := a.updatePhase.Get()
				return p == updateReady || p == updateRestarting
			}, func() {
				ui.Button("").Label(func() string {
					if a.updatePhase.Get() == updateRestarting {
						return "Restarting…"
					}
					return "Restart to update"
				}).Tooltip(func() string {
					if a.updatePhase.Get() == updateRestarting {
						return "Restarting…"
					}
					if up := a.availableUpdate.Get(); up != nil {
						return "Restart to update to " + up.Version
					}
					return "Restart to update"
				}).Style(updateBtn).Disabled(func() bool { return a.updatePhase.Get() == updateRestarting }).
					OnClick(func() { a.restartForUpdate() }).Children(func() {
					ui.Icon(icUpdate).Style(s.Width(18), s.Height(18))
				})
			}, nil)
			ui.Show(func() bool { return a.screen.Get() != "profiles" }, func() {
				iconBtnPlain(icCards, "Manage Profiles", func() { a.showScreen("profiles") })
			}, nil)
		})
		// Body switches between screens.
		ui.Show(func() bool { return a.screen.Get() == "home" }, func() { a.homeScreen() }, nil)
		ui.Show(func() bool { return a.screen.Get() == "folder" }, func() { a.folderScreen() }, nil)
		ui.Show(func() bool { return a.screen.Get() == "profiles" }, func() { a.profilesScreen() }, nil)
		// Overlays.
		a.profileEditor()
		a.applyDialog()
	})
}

func maxF(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

// entriesEqual compares entry slices for the entries signal.
func entriesEqual(a, b []model.Entry) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
