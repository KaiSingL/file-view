package profile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStoreLoadSeedsWhenMissing(t *testing.T) {
	dir := t.TempDir()
	s, err := Load(filepath.Join(dir, "profiles.json"))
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
	dir := t.TempDir()
	p := filepath.Join(dir, "profiles.json")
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
	dir := t.TempDir()
	p := filepath.Join(dir, "profiles.json")
	os.WriteFile(p, []byte("not json"), 0o644)
	s, err := Load(p)
	if err == nil {
		t.Error("want error for corrupt file")
	}
	if len(s.Profiles) != 2 {
		t.Errorf("fallback seeds = %d", len(s.Profiles))
	}
}
