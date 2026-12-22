package model

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync/atomic"

	"gopkg.in/yaml.v3"
)

// GroupsFile is the name of the YAML file stored in each organized folder.
const GroupsFile = "file_groups.yaml"

// Section is one titled group of files.
type Section struct {
	Header string   `yaml:"header"`
	Files  []string `yaml:"files"`
}

// FileGroups is the on-disk format of file_groups.yaml. Keys are "default"
// (files before the first section) and numeric string section ids.
type FileGroups struct {
	Groups map[string]*Section `yaml:"file_groups"`
}

// Entry is a flat, ordered item of the folder view: either a section
// header or a file belonging to the section above it.
type Entry struct {
	ID       int // in-memory row identity; never written to disk
	IsHeader bool
	Header   string // section title (headers only)
	File     string // file name (files only)
}

var entryIDSeq atomic.Int64

// NextEntryID returns an ID unique within this process for an in-memory entry.
func NextEntryID() int { return int(entryIDSeq.Add(1)) }

// normalizeEntries gives every entry a unique identity and keeps only the
// first reference to each file, so the list can never show a file twice.
func normalizeEntries(entries []Entry) []Entry {
	out := make([]Entry, 0, len(entries))
	seenFiles := make(map[string]bool, len(entries))
	seenIDs := make(map[int]bool, len(entries))
	for _, e := range entries {
		// Sections may share titles; their IDs keep them distinct.
		if !e.IsHeader {
			e.File = filepath.ToSlash(e.File)
			if e.File == "" || seenFiles[e.File] {
				continue
			}
			seenFiles[e.File] = true
		}
		if e.ID == 0 || seenIDs[e.ID] {
			e.ID = NextEntryID()
		}
		seenIDs[e.ID] = true
		out = append(out, e)
	}
	return out
}

// Read loads file_groups.yaml from dir. If missing, it lists the
// folder's files and returns a default (ungrouped) layout without
// writing anything yet.
func Read(dir string) ([]Entry, error) {
	b, err := os.ReadFile(filepath.Join(dir, GroupsFile))
	if err != nil {
		if os.IsNotExist(err) {
			entries, err := scanDefault(dir)
			if err != nil {
				return nil, err
			}
			return normalizeEntries(entries), nil
		}
		return nil, err
	}
	var fg FileGroups
	if err := yaml.Unmarshal(b, &fg); err != nil {
		return nil, fmt.Errorf("%s: %w", GroupsFile, err)
	}
	return normalizeEntries(fg.Entries()), nil
}

// Entries flattens the map into the ordered view. The "default" group
// (files before the first section) comes first, then sections in numeric
// key order.
func (fg *FileGroups) Entries() []Entry {
	keys := make([]string, 0, len(fg.Groups))
	for k := range fg.Groups {
		if k == "default" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return sectionLess(keys[i], keys[j]) })

	var entries []Entry
	if d := fg.Groups["default"]; d != nil {
		for _, f := range d.Files {
			entries = append(entries, Entry{File: f})
		}
	}
	for _, k := range keys {
		s := fg.Groups[k]
		if s == nil {
			continue
		}
		entries = append(entries, Entry{IsHeader: true, Header: s.Header})
		for _, f := range s.Files {
			entries = append(entries, Entry{File: f})
		}
	}
	return entries
}

func sectionLess(a, b string) bool {
	var na, nb int
	if _, err := fmt.Sscanf(a, "%d", &na); err != nil {
		return false
	}
	if _, err := fmt.Sscanf(b, "%d", &nb); err != nil {
		return true
	}
	return na < nb
}

// Write serializes entries back to file_groups.yaml in dir, with the
// same key layout the original app and PowerShell scripts produced.
func Write(dir string, entries []Entry) error {
	fg := FileFromEntries(entries)
	b, err := fg.Marshal()
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, GroupsFile), b, 0o644)
}

// FileFromEntries rebuilds the FileGroups map from a flat, ordered view.
// A file is written at most once, in its first section.
func FileFromEntries(entries []Entry) FileGroups {
	fg := FileGroups{Groups: map[string]*Section{}}
	var (
		cur  *Section
		n    int
		seen = make(map[string]bool, len(entries))
	)
	for _, e := range entries {
		if e.IsHeader {
			n++
			cur = &Section{Header: e.Header, Files: []string{}}
			fg.Groups[fmt.Sprintf("%d", n)] = cur
		} else {
			name := filepath.ToSlash(e.File)
			if name == "" || seen[name] {
				continue
			}
			seen[name] = true
			if cur == nil {
				d := fg.Groups["default"]
				if d == nil {
					d = &Section{Header: "", Files: []string{}}
					fg.Groups["default"] = d
				}
				d.Files = append(d.Files, name)
			} else {
				cur.Files = append(cur.Files, name)
			}
		}
	}
	return fg
}

// scanDefault lists files (not the yaml itself) for an unorganized folder.
func scanDefault(dir string) ([]Entry, error) {
	des, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var entries []Entry
	for _, de := range des {
		if de.IsDir() || de.Name() == GroupsFile {
			continue
		}
		entries = append(entries, Entry{File: de.Name()})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].File < entries[j].File })
	return entries, nil
}

// Reconcile adjusts entries to match the folder's current files: drops
// entries for files no longer on disk, removes duplicate file references,
// and inserts new files into the default group. Existing entry IDs are
// preserved; new files get fresh IDs.
func Reconcile(entries []Entry, dir string) []Entry {
	present := map[string]bool{}
	var names []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || d.Name() == GroupsFile {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		present[name] = true
		names = append(names, name)
		return nil
	})
	if err != nil {
		return entries
	}
	sort.Strings(names)

	known := make(map[string]bool, len(entries))
	seenIDs := make(map[int]bool, len(entries))
	out := make([]Entry, 0, len(entries))
	for _, e := range entries {
		if e.IsHeader {
			if e.ID == 0 || seenIDs[e.ID] {
				e.ID = NextEntryID()
			}
		} else {
			e.File = filepath.ToSlash(e.File)
			if !present[e.File] || known[e.File] {
				continue
			}
			known[e.File] = true
			if e.ID == 0 || seenIDs[e.ID] {
				e.ID = NextEntryID()
			}
		}
		seenIDs[e.ID] = true
		out = append(out, e)
	}

	insert := make([]Entry, 0, len(names))
	for _, n := range names {
		if !known[n] {
			insert = append(insert, Entry{ID: NextEntryID(), File: n})
		}
	}
	if len(insert) > 0 {
		// New files go to the default group: before the first header.
		firstHeader := len(out)
		for i, e := range out {
			if e.IsHeader {
				firstHeader = i
				break
			}
		}
		merged := make([]Entry, 0, len(out)+len(insert))
		merged = append(merged, out[:firstHeader]...)
		merged = append(merged, insert...)
		merged = append(merged, out[firstHeader:]...)
		out = merged
	}
	return out
}
