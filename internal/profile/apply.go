package profile

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"fileview/internal/model"
)

// ApplyResult reports what one application did.
type ApplyResult struct {
	Dir      string
	Sections int
	Files    int
	Err      error
}

// Apply writes file_groups.yaml for dir per the profile's rules: files
// directly in dir are grouped under the first matching rule's section,
// and each immediate subfolder becomes a section named after it holding
// its files as relative paths. Files matching no rule stay in the default
// (untitled) group. Existing file_groups.yaml in dir is overwritten.
func Apply(p *Profile, dir string) (ApplyResult, error) {
	result, err := p.PreviewFolder(dir)
	if err != nil {
		return ApplyResult{Dir: dir, Err: err}, err
	}
	entries := entriesFrom(result.Sections, result.Unmatched)
	if err := model.Write(dir, entries); err != nil {
		return ApplyResult{Dir: dir, Err: err}, err
	}
	return ApplyResult{Dir: dir, Sections: len(result.Sections), Files: result.Grouped()}, nil
}

// PreviewFolder previews applying p to dir without writing anything:
// direct files follow the profile rules, and every non-empty immediate
// subfolder is appended as a section named after the folder. Files below
// a subfolder are listed by their slash-separated path relative to dir.
func (p *Profile) PreviewFolder(dir string) (Result, error) {
	rootFiles, subfolders, err := folderContents(dir)
	if err != nil {
		return Result{}, err
	}
	sections, unmatched := p.Preview(rootFiles)
	sections = append(sections, subfolders...)
	return Result{Sections: sections, Unmatched: unmatched}, nil
}

// folderContents returns the direct files of dir and one section for
// each immediate subfolder that contains files.
func folderContents(dir string) (rootFiles []string, subfolders []Section, err error) {
	des, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, err
	}
	for _, de := range des {
		name := de.Name()
		if de.IsDir() {
			files, err := filesWithin(dir, filepath.Join(dir, name))
			if err != nil {
				return nil, nil, err
			}
			if len(files) > 0 {
				subfolders = append(subfolders, Section{Header: name, Files: files})
			}
			continue
		}
		if name == model.GroupsFile {
			continue
		}
		rootFiles = append(rootFiles, name)
	}
	slices.Sort(rootFiles)
	return rootFiles, subfolders, nil
}

// filesWithin lists every file below start as a slash-separated path
// relative to root. Groups files written by older versions are skipped.
func filesWithin(root, start string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(start, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || d.Name() == model.GroupsFile {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	slices.Sort(files)
	return files, err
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
