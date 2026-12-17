package profile

import (
	"os"
	"path/filepath"
	"testing"
)

// withMirror points the mirror at a temp dir for the test's duration.
func withMirror(t *testing.T, dir string) {
	t.Helper()
	old := mirrorDir
	mirrorDir = func() string { return dir }
	t.Cleanup(func() { mirrorDir = old })
}

func TestStoreSurvivesRebuild(t *testing.T) {
	withMirror(t, t.TempDir())
	dirA := t.TempDir() // old build's exe dir
	dirB := t.TempDir() // new build's exe dir
	pathA := filepath.Join(dirA, StoreFile)
	pathB := filepath.Join(dirB, StoreFile)

	// First build: open a folder, store saved beside its exe + mirror.
	s, err := Load(pathA)
	if err != nil {
		t.Fatal(err)
	}
	s.AddRecent("C:/Work/One")
	s.AddRecent("C:/Work/Two")
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	// Rebuild: the exe (and its store) is gone; new build loads.
	if err := os.Remove(pathA); err != nil {
		t.Fatal(err)
	}
	s2, err := Load(pathB)
	if err != nil {
		t.Fatal(err)
	}
	if len(s2.Recents) != 2 || s2.Recents[0] != "C:/Work/Two" {
		t.Fatalf("recents after rebuild = %v", s2.Recents)
	}
	if len(s2.Profiles) != 2 {
		t.Errorf("profiles after rebuild = %d", len(s2.Profiles))
	}
	// Saving from the new build writes both places again.
	s2.AddRecent("C:/Work/Three")
	if err := s2.Save(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(pathB); err != nil {
		t.Error("new exe dir store missing")
	}
	if _, err := os.Stat(filepath.Join(mirrorDir(), StoreFile)); err != nil {
		t.Error("mirror store missing")
	}
}

func TestStoreLoadSeedsWhenMissing(t *testing.T) {
	withMirror(t, t.TempDir())
	dir := t.TempDir()
	s, err := Load(filepath.Join(dir, StoreFile))
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Profiles) != 2 {
		t.Fatalf("seeded profiles = %d, want 2", len(s.Profiles))
	}
	if s.Profiles[0].Name != "RTPCS" || s.Profiles[1].Name != "VRMS" {
		t.Errorf("seeds: %q %q", s.Profiles[0].Name, s.Profiles[1].Name)
	}
}

func TestStoreRoundTrip(t *testing.T) {
	withMirror(t, t.TempDir())
	dir := t.TempDir()
	p := filepath.Join(dir, StoreFile)
	s, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	s.AddRecent("C:/First")
	s.AddRecent("C:/Second")
	s.AddRecent("C:/first") // dedup, case-insensitive
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	s2, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(s2.Recents) != 2 {
		t.Fatalf("recents = %v", s2.Recents)
	}
	// Re-adding the same folder (case-insensitively) moves it to the head
	// and keeps the newest spelling.
	if s2.Recents[0] != "C:/first" {
		t.Errorf("recents[0] = %q", s2.Recents[0])
	}
	if len(s2.Profiles) != 2 {
		t.Errorf("profiles = %d", len(s2.Profiles))
	}
}

func TestStoreCorruptFileFallsBack(t *testing.T) {
	withMirror(t, t.TempDir())
	dir := t.TempDir()
	p := filepath.Join(dir, StoreFile)
	os.WriteFile(p, []byte("not json"), 0o644)
	s, err := Load(p)
	if err == nil {
		t.Error("want error for corrupt file")
	}
	if len(s.Profiles) != 2 {
		t.Errorf("fallback seeds = %d", len(s.Profiles))
	}
}
