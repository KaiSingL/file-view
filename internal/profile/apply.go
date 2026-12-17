package profile

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"fileview/internal/model"
)

// ApplyScope selects which folders a profile is applied to.
type ApplyScope int

const (
	ScopeThisFolder ApplyScope = iota
	ScopeFolderAndSubfolders
)

// ApplyResult reports what one application did.
type ApplyResult struct {
	Dir      string
	Sections int
	Files    int
	Err      error
}

// Apply writes file_groups.yaml for dir per the profile's rules: every
// file in the folder is grouped under the first matching rule's section;
// files matching no rule go to the default (untitled) group. Existing
// file_groups.yaml in the folder is overwritten.
func Apply(p *Profile, dir string) (ApplyResult, error) {
	files, err := listFiles(dir)
	if err != nil {
		return ApplyResult{Dir: dir, Err: err}, err
	}
	sections, unmatched := p.Preview(files)
	entries := entriesFrom(sections, unmatched)
	if err := model.Write(dir, entries); err != nil {
		return ApplyResult{Dir: dir, Err: err}, err
	}
	n := 0
	for _, s := range sections {
		n += len(s.Files)
	}
	return ApplyResult{Dir: dir, Sections: len(sections), Files: n}, nil
}

// ApplyRecursive applies p to dir and each of its direct subfolders,
// returning per-folder results. Subfolders that already have a
// file_groups.yaml are skipped only when skipExisting is true.
func ApplyRecursive(p *Profile, dir string, skipExisting bool) []ApplyResult {
	results := []ApplyResult{}
	dirs := []string{dir}
	des, err := os.ReadDir(dir)
	if err == nil {
		for _, de := range des {
			if de.IsDir() {
				dirs = append(dirs, filepath.Join(dir, de.Name()))
			}
		}
	}
	for _, d := range dirs {
		if skipExisting && d != dir && hasGroupsFile(d) {
			continue
		}
		res, _ := Apply(p, d)
		results = append(results, res)
	}
	return results
}

func hasGroupsFile(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, model.GroupsFile))
	return err == nil
}

// listFiles returns the names of files in dir (not the yaml itself).
func listFiles(dir string) ([]string, error) {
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

// entriesFrom turns sections plus unmatched files into the flat model
// entries: unmatched files first (the default group), then each section.
func entriesFrom(sections []Section, unmatched []string) []model.Entry {
	var entries []model.Entry
	for _, f := range unmatched {
		entries = append(entries, model.Entry{File: f})
	}
	for _, s := range sections {
		entries = append(entries, model.Entry{IsHeader: true, Header: s.Header})
		for _, f := range s.Files {
			entries = append(entries, model.Entry{File: f})
		}
	}
	return entries
}

var _ = fmt.Sprintf // guard
