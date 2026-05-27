package vmexport

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Candidate is one export-zip candidate found on disk, with mtime.
type Candidate struct {
	Path    string
	ModTime time.Time
}

// DiscoverIn returns all Violentmonkey export-zip files under dir, newest
// first. Matching is case-insensitive on the filename prefix because
// Violentmonkey's installer uses lowercase `violentmonkey_...zip` on some
// platforms and capitalised `Violentmonkey_...zip` on others.
func DiscoverIn(dir string) ([]Candidate, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("vmexport: read %s: %w", dir, err)
	}
	out := make([]Candidate, 0, 4)
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		lower := strings.ToLower(name)
		if !strings.HasPrefix(lower, "violentmonkey_") || !strings.HasSuffix(lower, ".zip") {
			continue
		}
		full := filepath.Join(dir, name)
		st, err := os.Stat(full)
		if err != nil {
			continue
		}
		out = append(out, Candidate{Path: full, ModTime: st.ModTime()})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ModTime.After(out[j].ModTime)
	})
	return out, nil
}

// DefaultDownloadsDir returns the conventional Downloads directory for the
// current user.
func DefaultDownloadsDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Downloads"), nil
}
