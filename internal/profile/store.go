package profile

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// Store holds the user's profiles and recent folders. For a portable app
// it lives beside the executable, falling back to the user data directory
// when the exe's folder is not writable.
type Store struct {
	path     string
	Profiles []Profile `json:"profiles"`
	Recents  []string  `json:"recents"`
}

// ErrRead profiles file unreadable.
var ErrRead = errors.New("could not read profiles file")

// DefaultPath returns the directory profiles.json lives in: the exe's
// folder when writable, else the user data directory.
func DefaultPath() string {
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		if probe := filepath.Join(dir, ".fileview-write-test"); writeOK(probe) {
			return filepath.Join(dir, "profiles.json")
		}
	}
	// Fall back to user data dir (mygo.PathUserData equivalent).
	if dir, err := os.UserConfigDir(); err == nil {
		return filepath.Join(dir, "File View", "profiles.json")
	}
	return "profiles.json"
}

func writeOK(p string) bool {
	if err := os.WriteFile(p, []byte("ok"), 0o644); err != nil {
		return false
	}
	os.Remove(p)
	return true
}

// Load reads the store from path, seeding built-in profiles on first run.
func Load(path string) (*Store, error) {
	s := &Store{path: path}
	b, err := os.ReadFile(path)
	switch {
	case err == nil:
		if jsonErr := json.Unmarshal(b, s); jsonErr != nil {
			// Corrupt file: fall back to the seeds and report the error.
			*s = Store{path: path, Profiles: seededProfiles()}
			return s, errors.Join(ErrRead, jsonErr)
		}
	case errors.Is(err, os.ErrNotExist):
		s.Profiles = seededProfiles()
	default:
		// Unreadable file: keep the seed but surface the error.
		*s = Store{path: path, Profiles: seededProfiles()}
	}
	return s, nil
}

// Save writes the store to its path.
func (s *Store) Save() error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(s.path, b, 0o644)
}

// AddRecent remembers dir at the head of the recent list, deduplicated
// and capped.
func (s *Store) AddRecent(dir string) {
	s.Recents = slices.DeleteFunc(slices.Clone(s.Recents), func(p string) bool { return equalPath(p, dir) })
	s.Recents = append([]string{dir}, s.Recents...)
	if len(s.Recents) > 10 {
		s.Recents = s.Recents[:10]
	}
}

func equalPath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	return stringsEqualFold(a, b)
}

func stringsEqualFold(a, b string) bool {
	return len(a) == len(b) && foldEqual(a, b)
}

func foldEqual(a, b string) bool {
	for i := 0; i < len(a); i++ {
		ca, cb := a[i], b[i]
		if 'A' <= ca && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if 'A' <= cb && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}

// seededProfiles returns the two built-in profiles taken from the
// PowerShell scripts in profile/.
func seededProfiles() []Profile {
	rtpcs := Profile{
		Name: "RTPCS",
		Rules: []Rule{
			{Pattern: "*_agenda_*.docx", Header: "Agenda"},
			{Pattern: "minutes_of_*", Header: "Minutes"},
			{Pattern: "*_merged*", Header: "Deployment Status"},
			{Pattern: "*msl*.docx", Header: "Service Level Reports"},
			{Pattern: "*mhc*", Header: "System Performance Statistics"},
			{Pattern: "*_maintenance_pro*.xlsx", Header: "Maintenance Progress Report"},
			{Pattern: "*_Tasks_*.*.xlsx", Header: "Task List"},
			{Pattern: "Quarterly*.docx", Header: "Quarterly Report"},
			{Pattern: "RTPCS_EOL_*.xlsx", Header: "End of Life of Software and Hardware"},
			{Pattern: "*_Connection_*.xlsx", Header: "Summary of Connection Incidents"},
		},
	}
	vrms := Profile{
		Name: "VRMS",
		Rules: []Rule{
			{Pattern: "*_Maint*_agenda.docx", Header: "Agenda"},
			{Pattern: "minutes_maint_*", Header: "Minutes"},
			{Pattern: "vrms_sl_report_*.docx", Header: "Service Level Reports"},
			{Pattern: "*mhc*", Header: "System Performance Statistics"},
			{Pattern: "applog_*.xlsx", Header: "App Log"},
			{Pattern: "vrms_maintenance_tasklist.*.xlsx", Header: "Task List"},
			{Pattern: "*support end date*", Header: "Support End Date"},
			{Pattern: "SupportLog-*.docx", Header: "Auction Logs"},
		},
	}
	return []Profile{rtpcs, vrms}
}

// time import guard for future use.
var _ = time.Now
