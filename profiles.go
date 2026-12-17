package main

import (
	"os"
	"slices"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"fileview/internal/model"
	"fileview/internal/profile"
)

// ---------- Profiles screen ----------

var (
	profileCard = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(12, 16), s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Surface), s.Width(s.Fill))
	ruleRow     = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(6, 8), s.Radius(6))
)

func (a *app) profilesScreen() {
	ui.Column().Style(s.Grow(1), s.Padding(16, 20)).Children(func() {
		ui.Row().Style(s.Gap(8), s.Margin(0, 0, 12, 0)).Children(func() {
			ui.PrimaryButton("New Profile").OnClick(func() { a.editProfile(nil) })
			ui.Button("Done").OnClick(func() { a.doneProfiles() })
		})
		ui.Show(func() bool { return len(a.store.Profiles) == 0 }, func() {
			ui.Text("No profiles yet. Create one to generate section titles from file-name rules.").Style(muted)
		}, func() {
			ui.List(func() []*profile.Profile {
				out := make([]*profile.Profile, len(a.store.Profiles))
				for i := range a.store.Profiles {
					out[i] = &a.store.Profiles[i]
				}
				return out
			}, func(p *profile.Profile) string {
				return p.Name
			}, func(p *profile.Profile, _ ui.ListRow) {
				ui.Row().Style(profileCard).Children(func() {
					ui.Column().Style(s.Grow(1)).Children(func() {
						ui.Text(p.Name).Style(s.FontWeight(s.Bold))
						ui.Text(strconv.Itoa(len(p.Rules)) + " rules").Style(muted)
					})
					ui.Button("Duplicate").OnClick(func() { a.duplicateProfile(*p) })
					ui.Button("Delete").OnClick(func() { a.deleteProfile(p) })
					ui.Button("Edit").OnClick(func() { a.editProfile(p) })
				})
			}).Label("Profiles").Style(s.Grow(1))
		})
	})
}

// deleteProfile removes the profile from the store.
func (a *app) deleteProfile(p *profile.Profile) {
	a.store.Profiles = slices.DeleteFunc(a.store.Profiles, func(x profile.Profile) bool { return x.Name == p.Name })
	a.saveStore()
}

// doneProfiles returns to the previous screen (folder if open, else home).
func (a *app) doneProfiles() {
	if a.folder != "" {
		a.screen.Set("folder")
		return
	}
	a.screen.Set("home")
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
		panel.Style(s.Width(560), s.Padding(24))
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
				ui.Button("×").Style(toolbarBtn).OnClick(func() {
					rules.Update(func(rs []profile.Rule) []profile.Rule {
						return slices.DeleteFunc(slices.Clone(rs), func(x profile.Rule) bool { return x == r })
					})
				})
			})
		}).RowStyle(s.Direction(s.Horizontal)).Reorder(func(rows []int, to int) {
			rules.Set(ui.MoveItems(rules.Peek(), rows, to))
		}).Label("Rules").Style(s.Height(260), s.Grow(1))
		ui.Button("Add Rule").OnClick(func() {
			rules.Update(func(rs []profile.Rule) []profile.Rule {
				return append(slices.Clone(rs), profile.Rule{})
			})
		})
		ui.Row().Style(s.Gap(8), s.Justify(s.End), s.Margin(0, 12, 0, 0)).Children(func() {
			ui.Button("Cancel").OnClick(func() { a.editing.Set(nil) })
			ui.PrimaryButton("Save").OnClick(func() {
				p.Name = name.Peek()
				p.Rules = rules.Peek()
				a.commitProfile(p)
				a.editing.Set(nil)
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
	a.applyMsg.Set("")
	a.applying.Set(&applyState{profileName: a.store.Profiles[0].Name})
}

// applyState is the apply dialog's state.
type applyState struct {
	profileName string
	recursive   bool
}

func (a *app) applyDialog() {
	ui.DialogFor(a.applying, func(st *applyState, panel ui.Element) {
		panel.Style(s.Width(440), s.Padding(24))
		ui.Text("Apply Profile").Style(s.FontSize(18), s.FontWeight(s.Bold))
		ui.Text("to " + a.folder).Style(muted)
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
		scope := ui.NewSignal(false)
		ui.Checkbox(scope, "Include subfolders")
		ui.Show(func() bool { return a.applyMsg.Get() != "" }, func() {
			ui.Text(a.applyMsg).Style(muted)
		}, nil)
		ui.Row().Style(s.Gap(8), s.Justify(s.End), s.Margin(0, 12, 0, 0)).Children(func() {
			ui.Button("Preview").OnClick(func() {
				st.profileName = chosen.Get()
				a.previewApply(st)
			})
			ui.Button("Cancel").OnClick(func() { a.applying.Set(nil) })
			ui.PrimaryButton("Apply").OnClick(func() {
				st.profileName = chosen.Get()
				st.recursive = scope.Get()
				a.doApply(st)
			})
		})
	})
}

// previewApply shows what the current profile would produce.
func (a *app) previewApply(st *applyState) {
	files, _ := listFilesOf(a.folder)
	sections, unmatched := a.currentProfile(st).Preview(files)
	grouped := 0
	for _, sec := range sections {
		grouped += len(sec.Files)
	}
	msg := strconv.Itoa(len(sections)) + " sections, " + strconv.Itoa(grouped) + " files grouped"
	if len(unmatched) > 0 {
		msg += "; " + strconv.Itoa(len(unmatched)) + " left ungrouped"
	}
	a.applyMsg.Set(msg)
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
	if p == nil || a.folder == "" {
		return
	}
	folder := a.folder
	recursive := st.recursive
	c := ui.Current()
	go func() {
		if recursive {
			profile.ApplyRecursive(p, folder, false)
		} else {
			profile.Apply(p, folder)
		}
		c.After(0, func() {
			a.openFolder(folder)
			a.applying.Set(nil)
		})
	}()
}

// listFilesOf lists file names in dir for preview.
func listFilesOf(dir string) ([]string, error) {
	des, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, de := range des {
		if de.IsDir() || de.Name() == model.GroupsFile {
			continue
		}
		files = append(files, de.Name())
	}
	slices.Sort(files)
	return files, nil
}
