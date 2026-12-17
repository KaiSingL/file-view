package main

import (
	"context"
	"flag"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"fileview/internal/model"
	"fileview/internal/profile"
)

func main() {
	capture := flag.String("capture", "", "write a PNG of the window to this path once it shows, then quit")
	screen := flag.String("screen", "", "start on this screen: home, folder or profiles (with -folder)")
	folder := flag.String("folder", "", "folder to open at start")
	flag.Parse()
	mygo.App.SetName("File View")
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
	folder  string
	entries *ui.Signal[[]model.Entry]
	// screen is "home", "folder" or "profiles".
	screen *ui.Signal[string]
	// editing is the profile being edited, nil when none.
	editing *ui.Signal[*profile.Profile]
	// editingOrigin is the store name of the profile being edited, "" for new.
	editingOrigin string
	// applying is the apply dialog's state, nil when closed.
	applying *ui.Signal[*applyState]
	applyMsg *ui.Signal[string]
	// watch cancels the folder watcher.
	watch context.CancelFunc
	// uiCtx is the window's ui context, captured when the view first runs;
	// goroutines use it to hop back to the main thread.
	uiCtx *ui.Context
}

func newApp() *app {
	store, err := profile.Load(profile.DefaultPath())
	if err != nil {
		log.Printf("profiles: %v", err)
	}
	return &app{
		store:    store,
		entries:  ui.NewSignalFunc([]model.Entry{}, entriesEqual),
		screen:   ui.NewSignal("home"),
		editing:  ui.NewSignal[*profile.Profile](nil),
		applying: ui.NewSignal[*applyState](nil),
		applyMsg: ui.NewSignal(""),
	}
}

var (
	page       = s.Of(s.Direction(s.Vertical), s.Width(s.Fill), s.Height(s.Fill))
	titleStyle = s.Of(s.FontSize(20), s.FontWeight(s.Bold))
	muted      = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	toolbarBtn = s.Of(s.MinWidth(30), s.NoShrink(true))
)

// view is the window's root view: a custom title bar drawn under the
// system window controls, and the screen switch below it.
func (a *app) view() {
	a.uiCtx = ui.Current()
	ui.Shortcut(ui.Cmd, ui.KeyK, func() { a.addHeader() })
	ui.Shortcut(ui.Cmd, ui.KeyBackspace, func() { a.goHome() })
	ui.Column().Style(page).Children(func() {
		c := ui.Current()
		bar := c.TitleBar()
		ui.Row().DragWindow().Style(s.Dynamic(func() s.Attr {
			b := bar.Get()
			return s.Of(s.Height(maxF(b.Height, 40)), s.Padding(0, b.Right+12, 0, b.Left+12), s.Align(s.Center), s.Gap(8))
		})).Children(func() {
			ui.Show(func() bool { return a.screen.Get() != "home" }, func() {
				ui.Button("").Label("Back").Tooltip("Back to folder picker (Ctrl+Backspace)").Style(toolbarBtn).OnClick(func() { a.goHome() }).Children(func() {
					ui.Icon(icBack)
				})
			}, nil)
			ui.Text(func() string {
				switch a.screen.Get() {
				case "folder":
					if a.folder == "" {
						return "File View"
					}
					return filepath.Base(a.folder)
				case "profiles":
					return "Profiles"
				default:
					return "File View"
				}
			}).Style(titleStyle)
			// Pushes the profiles button to the right end of the bar.
			ui.Box().Style(s.Grow(1))
			ui.Button("").Label("Manage Profiles").Tooltip("Manage Profiles").Style(toolbarBtn).OnClick(func() {
				if a.screen.Get() == "profiles" {
					a.doneProfiles()
					return
				}
				a.screen.Set("profiles")
			}).Children(func() {
				ui.Icon(icSliders)
			})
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
