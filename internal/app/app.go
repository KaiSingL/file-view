package app

import (
	"context"
	"flag"
	"fmt"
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
	// availableUpdate is the signed MyGo update found at launch, nil for none.
	availableUpdate *ui.Signal[*mygo.Update]
	// updatePhase is updateIdle, updateDownloading, updateReady or updateFailed.
	updatePhase *ui.Signal[int]
	// updateProgress is the download percentage, 0 to 100.
	updateProgress *ui.Signal[int]
	// updatePrompt shows the restart or failure dialog when non-nil.
	updatePrompt *ui.Signal[*updatePromptState]
	// updateOnce makes the launch check run at most once.
	updateOnce sync.Once
	// These hooks are replaceable in tests.
	updatesEnabled func() bool
	checkUpdate    func(context.Context) (*mygo.Update, error)
	installUpdate  func(context.Context, *mygo.Update, func(int64, int64)) error
	relaunch       func()
	openPath       func(string) error
	// watch cancels the folder watcher.
	watch context.CancelFunc
	// uiCtx is the window's ui context, captured when the view first runs;
	// goroutines use it to hop back to the main thread.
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
	updateFailed
)

type updatePromptState struct {
	version string
	errText string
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
		updateProgress:  ui.NewSignal(0),
		updatePrompt:    ui.NewSignal[*updatePromptState](nil),
		updatesEnabled:  mygo.Updater.Enabled,
		checkUpdate:     mygo.Updater.Check,
		installUpdate: func(ctx context.Context, up *mygo.Update, progress func(int64, int64)) error {
			return up.Install(ctx, progress)
		},
		relaunch: func() { mygo.App.Relaunch() },
		openPath: mygo.Shell.OpenPath,
	}
}

// startUpdateCheck asks MyGo's signed updater once per launch. Failures are
// silent; the update button only appears when a newer release exists.
func (a *app) startUpdateCheck() {
	a.updateOnce.Do(func() {
		if a.updatesEnabled == nil || !a.updatesEnabled() || a.checkUpdate == nil || a.uiCtx == nil {
			return
		}
		check, c := a.checkUpdate, a.uiCtx
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			up, err := check(ctx)
			if err != nil || up == nil {
				return
			}
			c.After(0, func() {
				a.availableUpdate.Set(up)
				a.updateProgress.Set(0)
				a.updatePhase.Set(updateIdle)
			})
		}()
	})
}

// downloadUpdate starts installing the available update in the background.
// MyGo verifies its signature and stages it on disk; the running app stays
// untouched until the user chooses to restart.
func (a *app) downloadUpdate() {
	up := a.availableUpdate.Peek()
	if up == nil || a.updatePhase.Peek() != updateIdle || a.installUpdate == nil || a.uiCtx == nil {
		return
	}
	a.updatePhase.Set(updateDownloading)
	a.updateProgress.Set(0)
	install, c := a.installUpdate, a.uiCtx
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		lastPercent := -1
		err := install(ctx, up, func(done, total int64) {
			if total <= 0 {
				return
			}
			pct := int(done * 100 / total)
			if pct > 100 {
				pct = 100
			}
			if pct == lastPercent {
				return
			}
			lastPercent = pct
			c.After(0, func() {
				if a.updatePhase.Peek() == updateDownloading {
					a.updateProgress.Set(pct)
				}
			})
		})
		c.After(0, func() {
			if err != nil {
				a.updatePhase.Set(updateFailed)
				a.updatePrompt.Set(&updatePromptState{errText: err.Error()})
				return
			}
			a.updateProgress.Set(100)
			a.updatePhase.Set(updateReady)
			a.updatePrompt.Set(&updatePromptState{version: up.Version})
		})
	}()
}

// closeUpdatePrompt dismisses the update dialog. A ready update stays on
// disk for the next launch; a failed one resets so the user can retry.
func (a *app) closeUpdatePrompt() {
	a.updatePrompt.Set(nil)
}

// updatePromptDismissed runs when the prompt closes, whether by a button or
// Escape/outside click.
func (a *app) updatePromptDismissed(st *updatePromptState) {
	if st == nil {
		return
	}
	if st.errText == "" {
		a.availableUpdate.Set(nil)
		a.updateProgress.Set(0)
	}
	a.updatePhase.Set(updateIdle)
}

// updateTooltip describes the update button's current state.
func (a *app) updateTooltip() string {
	switch a.updatePhase.Get() {
	case updateDownloading:
		return fmt.Sprintf("Downloading update… %d%%", a.updateProgress.Get())
	case updateReady:
		return "Update ready to restart"
	}
	if up := a.availableUpdate.Get(); up != nil {
		return "Update available: " + up.Version
	}
	return "Update available"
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
	a.uiCtx = ui.Current()
	a.startUpdateCheck()
	c := a.uiCtx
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
			ui.Show(func() bool { return a.availableUpdate.Get() != nil }, func() {
				ui.Button("").Label(func() string {
					if a.updatePhase.Get() == updateDownloading {
						return fmt.Sprintf("Downloading update %d%%", a.updateProgress.Get())
					}
					return "Update available"
				}).Tooltip(a.updateTooltip).Style(updateBtn, s.Dynamic(func() s.Attr {
					if a.updatePhase.Get() == updateDownloading {
						return s.Of(s.Width(52), s.Padding(0, 8))
					}
					return s.Of(s.Width(30), s.Padding(0))
				})).Disabled(func() bool { return a.updatePhase.Get() != updateIdle }).
					OnClick(func() { a.downloadUpdate() }).Children(func() {
					ui.Show(func() bool { return a.updatePhase.Get() == updateDownloading }, func() {
						ui.Text(func() string { return fmt.Sprintf("%d%%", a.updateProgress.Get()) }).
							Style(s.FontSize(12), s.FontWeight(s.Bold), s.NoWrap(true))
					}, func() {
						ui.Icon(icUpdate).Style(s.Width(18), s.Height(18))
					})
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
		a.updatePromptDialog()
	})
}

// updatePromptDialog asks to restart after an update is installed, or
// reports an install failure.
func (a *app) updatePromptDialog() {
	ui.Watch(a.updatePrompt.Get, func(cur, prev *updatePromptState) {
		if cur == nil && prev != nil {
			a.updatePromptDismissed(prev)
		}
	})
	ui.DialogFor(a.updatePrompt, func(st *updatePromptState, panel ui.Element) {
		panel.Style(modalPanel)
		if st.errText != "" {
			ui.Text("Update failed").Style(s.FontSize(18), s.FontWeight(s.Bold))
			ui.Text("File View could not install the update. Please try again.").Style(s.TextColor(s.Palette.Text))
			ui.Text(st.errText).Style(muted)
			ui.Box().Style(s.Grow(1))
			ui.Row().Style(s.Gap(8), s.Justify(s.End), s.NoShrink(true)).Children(func() {
				ui.PrimaryButton("Close").OnClick(func() { a.closeUpdatePrompt() })
			})
			return
		}
		ui.Text("Update ready").Style(s.FontSize(18), s.FontWeight(s.Bold))
		ui.Text(fmt.Sprintf("File View %s has been downloaded and installed. Restart now to use it.", st.version)).Style(s.TextColor(s.Palette.Text))
		ui.Box().Style(s.Grow(1))
		ui.Row().Style(s.Gap(8), s.Justify(s.End), s.NoShrink(true)).Children(func() {
			ui.Button("").Label("Later").Style(ghostBtn).OnClick(func() { a.closeUpdatePrompt() }).Children(func() {
				ui.Icon(icX)
				ui.Text("Later").Style(s.NoWrap(true))
			})
			ui.PrimaryButton("").Label("Restart Now").OnClick(func() {
				if a.relaunch != nil {
					a.relaunch()
				}
			}).Children(func() {
				ui.Icon(icUpdate)
				ui.Text("Restart Now").Style(s.NoWrap(true))
			})
		})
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
