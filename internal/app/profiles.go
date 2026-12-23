package app

import (
	"path/filepath"
	"slices"
	"strconv"

	"fileview/internal/profile"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ---------- Profiles screen ----------

var (
	profileRow = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(12, 16))
	// listCard wraps the whole profile list in one bordered surface.
	listCard = s.Of(s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Surface), s.Width(s.Fill))
	ruleRow  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(6, 8), s.Radius(6))
)

func (a *app) profilesScreen() {
	ui.Column().Style(s.Grow(1), s.Padding(16, 20)).Children(func() {
		ui.Row().Style(s.Gap(8), s.Margin(0, 0, 12, 0)).Children(func() {
			// Context: which folder Apply targets.
			ui.Show(func() bool { return a.folder.Get() != "" }, func() {
				ui.Text(func() string { return "Applying to: " + filepath.Base(a.folder.Get()) }).Style(muted)
			}, nil)
			ui.Box().Style(s.Grow(1))
			ui.Button("").Label("New Profile").Tooltip("New Profile").Style(ghostBtn).OnClick(func() { a.editProfile(nil) }).Children(func() {
				ui.Icon(icPlus)
				ui.Text("New Profile").Style(s.NoWrap(true))
			})
		})
		ui.Show(func() bool { return len(a.store.Profiles) == 0 }, func() {
			ui.Text("No profiles yet. Create one to generate section titles from file-name rules.").Style(muted)
		}, func() {
			ui.Column().Style(listCard).Children(func() {
				ui.List(func() []*profile.Profile {
					out := make([]*profile.Profile, len(a.store.Profiles))
					for i := range a.store.Profiles {
						out[i] = &a.store.Profiles[i]
					}
					return out
				}, func(p *profile.Profile) string {
					return p.Name
				}, func(p *profile.Profile, r ui.ListRow) {
					// Handlers run untracked: read the row's index there.
					at := func() int { return ui.Untrack(r.Index) }
					ui.Row().Style(profileRow).Children(func() {
						ui.Column().Style(s.Grow(1)).Children(func() {
							ui.Text(p.Name).Style(s.FontWeight(s.Bold))
							ui.Text(strconv.Itoa(len(p.Rules)) + " rules").Style(muted)
						})
						// Apply to the open folder, when one is open.
						ui.Show(func() bool { return a.folder.Get() != "" }, func() {
							iconBtnPlain(icWand, "Apply to "+filepath.Base(a.folder.Peek()), func() {
								a.applyProfileAt(at())
							})
						}, nil)
						iconBtnPlain(icPencil, "Edit", func() { a.editProfile(p) })
						iconBtnPlain(icCopy, "Duplicate", func() { a.duplicateProfileAt(at()) })
						iconBtnPlain(icTrash, "Delete", func() { a.deleteProfileAt(at()) })
					})
				}).RowStyle(s.Hover(s.Background(s.Palette.SurfaceHover))).Label("Profiles")
			})
		})
	})
}

// plainBtn styles: no border, no background — just the content, with a
// subtle hover.
var plainBtn = s.Of(
	s.Padding(4),
	s.Radius(6),
	s.Background(s.Transparent),
	s.BorderWidth(0),
	s.Hover(s.Background(s.Palette.SurfaceHover)),
)

// ghostBtn is a plain text+icon button: no border, no background.
var ghostBtn = s.Of(plainBtn, s.Gap(6), s.Align(s.Center))

// iconBtnPlain is an icon-only borderless button.
func iconBtnPlain(ic *ui.SVG, label string, run func()) ui.Element {
	return ui.Button("").Label(label).Tooltip(label).Style(s.Of(plainBtn, toolbarBtn)).OnClick(run).Children(func() {
		ui.Icon(ic).Style(s.Width(18), s.Height(18))
	})
}

// deleteProfileAt removes the profile at index i from the store.
func (a *app) deleteProfileAt(i int) {
	if i < 0 || i >= len(a.store.Profiles) {
		return
	}
	a.store.Profiles = slices.Delete(a.store.Profiles, i, i+1)
	a.saveStore()
}

// duplicateProfileAt inserts a copy of the profile at index i after it.
func (a *app) duplicateProfileAt(i int) {
	if i < 0 || i >= len(a.store.Profiles) {
		return
	}
	dup := a.store.Profiles[i]
	dup.Name = a.uniqueName(dup.Name)
	dup.Rules = slices.Clone(dup.Rules)
	a.store.Profiles = slices.Insert(a.store.Profiles, i+1, dup)
	a.saveStore()
}

// uniqueName returns name made unique by suffixing " copy", " copy 2", ...
func (a *app) uniqueName(name string) string {
	taken := map[string]bool{}
	for _, p := range a.store.Profiles {
		taken[p.Name] = true
	}
	if !taken[name] {
		return name
	}
	for n := 1; ; n++ {
		candidate := name + " copy"
		if n > 1 {
			candidate = name + " copy " + strconv.Itoa(n)
		}
		if !taken[candidate] {
			return candidate
		}
	}
}

// doneProfiles returns to the screen that opened Profiles.
func (a *app) doneProfiles() {
	a.goBack()
}

// editProfile opens the editor for the profile, or a new one for nil.
func (a *app) editProfile(p *profile.Profile) {
	var copyOf profile.Profile
	if p != nil {
		copyOf = *p
		copyOf.Rules = slices.Clone(p.Rules)
		a.editingOrigin = p.Name
	} else {
		copyOf = profile.Profile{Name: "New Profile", Rules: []profile.Rule{}}
		a.editingOrigin = ""
	}
	a.editing.Set(&copyOf)
}

// duplicateProfile appends a copy of the profile.
func (a *app) duplicateProfile(p profile.Profile) {
	dup := p
	dup.Name = p.Name + " copy"
	dup.Rules = slices.Clone(p.Rules)
	a.store.Profiles = append(a.store.Profiles, dup)
	a.saveStore()
}

// ---------- Profile editor (dialog) ----------

func (a *app) profileEditor() {
	ui.DialogFor(a.editing, func(p *profile.Profile, panel ui.Element) {
		panel.Style(s.Width(560), s.MaxHeight(s.Percent(100)), s.MinHeight(0), s.Margin(28, 0, 0, 0), s.Padding(24))
		name := ui.NewSignal(p.Name)
		rules := ui.NewSignalFunc(p.Rules, func(a, b []profile.Rule) bool { return false })
		ui.Text("Profile").Style(s.FontSize(18), s.FontWeight(s.Bold))
		ui.TextInput(name).Placeholder("Profile name").Label("Name")
		ui.Text("Rules (first match wins)").Style(s.Of(muted, s.FontWeight(s.Bold), s.Margin(8, 0)))
		ui.List(rules, func(r profile.Rule) string { return r.Pattern + "→" + r.Header }, func(r profile.Rule, row ui.ListRow) {
			ui.Row().Style(ruleRow).Children(func() {
				pat := ui.NewSignal(r.Pattern)
				hdr := ui.NewSignal(r.Header)
				ui.TextInput(pat).Placeholder("Pattern, e.g. *_agenda_*.docx").Style(s.Width(260)).Label("Pattern")
				ui.Text("→").Style(muted)
				ui.TextInput(hdr).Placeholder("Section title").Style(s.Grow(1)).Label("Section title")
				iconBtnPlain(icX, "Delete rule", func() {
					rules.Update(func(rs []profile.Rule) []profile.Rule {
						i := slices.Index(rs, r)
						if i < 0 {
							return rs
						}
						return slices.Delete(slices.Clone(rs), i, i+1)
					})
				})
			})
		}).RowStyle(s.Direction(s.Horizontal)).Reorder(func(rows []int, to int) {
			rules.Set(ui.MoveItems(rules.Peek(), rows, to))
		}).Label("Rules").Style(s.Grow(1), s.Shrink(1), s.MinHeight(40), s.MaxHeight(260))
		ui.Button("").Label("Add Rule").Style(s.NoShrink(true)).OnClick(func() {
			rules.Update(func(rs []profile.Rule) []profile.Rule {
				return append(slices.Clone(rs), profile.Rule{})
			})
		}).Children(func() {
			ui.Icon(icPlus)
			ui.Text("Add Rule").Style(s.NoWrap(true))
		})
		ui.Row().Style(s.Gap(8), s.Justify(s.End), s.Margin(0, 12, 0, 0), s.NoShrink(true)).Children(func() {
			ui.Button("").Label("Cancel").Tooltip("Cancel").Style(ghostBtn).OnClick(func() { a.editing.Set(nil) }).Children(func() {
				ui.Icon(icX)
				ui.Text("Cancel").Style(s.NoWrap(true))
			})
			ui.Button("").Label("Save").Tooltip("Save profile").Style(s.Of(plainBtn, s.Gap(6), s.Align(s.Center))).OnClick(func() {
				p.Name = name.Peek()
				p.Rules = rules.Peek()
				a.commitProfile(p)
				a.editing.Set(nil)
			}).Children(func() {
				ui.Icon(icSave)
				ui.Text("Save").Style(s.NoWrap(true))
			})
		})
	})
}

// commitProfile stores the edited profile: replaces the one it was edited
// from (by a.editingOrigin), or appends when new.
func (a *app) commitProfile(p *profile.Profile) {
	if a.editingOrigin != "" {
		a.store.Profiles = slices.DeleteFunc(a.store.Profiles, func(x profile.Profile) bool { return x.Name == a.editingOrigin })
	}
	if p.Name != "" {
		a.store.Profiles = append(a.store.Profiles, *p)
	}
	a.saveStore()
}

// ---------- Apply dialog ----------

func (a *app) openApplyDialog() {
	if len(a.store.Profiles) == 0 {
		return
	}
	name := a.store.Profiles[0].Name
	a.applying.Set(&applyState{profileName: name, preview: a.applyPreview(name)})
}

// applyProfileAt opens the apply dialog with the profile at index i chosen.
func (a *app) applyProfileAt(i int) {
	if i < 0 || i >= len(a.store.Profiles) || a.folder.Get() == "" {
		return
	}
	name := a.store.Profiles[i].Name
	a.applying.Set(&applyState{profileName: name, preview: a.applyPreview(name)})
}

// applyPreview computes what applying the named profile to the open folder
// would do right now.
func (a *app) applyPreview(name string) *profile.Result {
	p := a.currentProfile(&applyState{profileName: name})
	if p == nil || a.folder.Get() == "" {
		return nil
	}
	r, err := p.PreviewFolder(a.folder.Get())
	if err != nil {
		return nil
	}
	return &r
}

// applyState is the apply dialog's state.
type applyState struct {
	profileName string
	preview     *profile.Result
}

func (a *app) applyDialog() {
	ui.DialogFor(a.applying, func(st *applyState, panel ui.Element) {
		panel.Style(s.Width(480), s.MaxHeight(s.Percent(100)), s.MinHeight(0), s.Margin(28, 0, 0, 0), s.Padding(24))
		ui.Text("Apply Profile").Style(s.FontSize(18), s.FontWeight(s.Bold))
		ui.Text(func() string { return "to " + a.folder.Get() }).Style(muted)
		ui.Text("Profile").Style(s.FontWeight(s.Bold))
		names := func() []string {
			out := []string{}
			for _, p := range a.store.Profiles {
				out = append(out, p.Name)
			}
			return out
		}
		chosen := ui.NewSignal(st.profileName)
		ui.Select(chosen, names()).Label("Profile")
		ui.Text("Files here follow the profile rules. Each subfolder becomes its own section.").Style(muted)
		// The preview is computed as the dialog opens and follows the chosen
		// profile, so there is no separate Preview action.
		result := ui.NewSignalFunc[*profile.Result](st.preview, func(a, b *profile.Result) bool { return a == b })
		ui.Watch(chosen.Get, func(name, prev string) {
			if prev == "" {
				return
			}
			result.Set(a.applyPreview(name))
		})
		ui.Show(func() bool { return result.Get() != nil }, func() {
			a.previewPanel(result)
		}, nil)
		ui.Row().Style(s.Gap(8), s.Justify(s.End), s.Margin(0, 12, 0, 0), s.NoShrink(true)).Children(func() {
			ui.Button("").Label("Cancel").Tooltip("Cancel").Style(ghostBtn).OnClick(func() { a.applying.Set(nil) }).Children(func() {
				ui.Icon(icX)
				ui.Text("Cancel").Style(s.NoWrap(true))
			})
			ui.PrimaryButton("").Label("Apply").OnClick(func() {
				st.profileName = chosen.Get()
				a.doApply(st)
			}).Children(func() {
				ui.Icon(icWand)
				ui.Text("Apply").Style(s.NoWrap(true))
			})
		})
	})
}

// previewPanel renders the preview result in a scrollable container:
// each section as a titled group of file names, then the ungrouped files.
func (a *app) previewPanel(result *ui.Signal[*profile.Result]) {
	ui.ScrollView().Style(s.Of(
		s.Width(s.Fill),
		s.MaxHeight(340),
		s.MinHeight(80),
		s.Shrink(1),
		s.Margin(0, 0, 12, 0),
		s.Radius(8),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Background(s.Palette.Surface),
	)).Children(func() {
		ui.Column().Style(s.Padding(10, 12), s.Gap(8), s.Width(s.Fill)).Children(func() {
			r := result.Peek()
			ui.Text(func() string {
				if r == nil {
					return ""
				}
				msg := strconv.Itoa(len(r.Sections)) + " sections, " + strconv.Itoa(r.Grouped()) + " files grouped"
				if len(r.Unmatched) > 0 {
					msg += "; " + strconv.Itoa(len(r.Unmatched)) + " ungrouped"
				}
				return msg
			}).Style(muted)
			ui.Show(func() bool { return r != nil && len(r.Sections) > 0 }, func() {
				ui.List(func() []profile.Section {
					if r := result.Get(); r != nil {
						return r.Sections
					}
					return nil
				}, func(sec profile.Section) string { return sec.Header }, func(sec profile.Section, _ ui.ListRow) {
					ui.Column().Style(s.Gap(2)).Children(func() {
						ui.Text(sec.Header).Style(s.FontWeight(s.Bold))
						for _, f := range sec.Files {
							ui.Text(f).Style(s.Of(muted, s.Padding(0, 0, 0, 12)))
						}
					})
				}).Label("Preview sections")
			}, nil)
			ui.Show(func() bool { return r != nil && len(r.Unmatched) > 0 }, func() {
				ui.Text("Ungrouped").Style(s.Of(muted, s.FontWeight(s.Bold)))
				for _, f := range r.Unmatched {
					ui.Text(f).Style(s.Of(muted, s.Padding(0, 0, 0, 12)))
				}
			}, nil)
		})
	})
}

// currentProfile returns the profile selected in the apply dialog.
func (a *app) currentProfile(st *applyState) *profile.Profile {
	for i := range a.store.Profiles {
		if a.store.Profiles[i].Name == st.profileName {
			return &a.store.Profiles[i]
		}
	}
	return nil
}

// doApply runs the profile on the folder, then reloads it.
func (a *app) doApply(st *applyState) {
	p := a.currentProfile(st)
	if p == nil || a.folder.Get() == "" {
		return
	}
	folder := a.folder.Get()
	c := a.uiCtx
	go func() {
		_, _ = profile.Apply(p, folder)
		c.After(0, func() {
			a.openFolder(folder)
			a.applying.Set(nil)
		})
	}()
}
