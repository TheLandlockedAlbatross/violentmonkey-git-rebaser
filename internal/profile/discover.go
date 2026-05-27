package profile

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Entry is one profile discovered from profiles.ini.
type Entry struct {
	Name string // "default-release"
	Path string // canonical absolute path
}

// DefaultProfilesDir returns the directory containing Firefox's profiles.ini
// for the current OS.
func DefaultProfilesDir() (string, error) {
	switch runtime.GOOS {
	case "linux":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, ".mozilla", "firefox"), nil
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, "Library", "Application Support", "Firefox"), nil
	case "windows":
		appdata := os.Getenv("APPDATA")
		if appdata == "" {
			return "", errors.New("profile: APPDATA not set")
		}
		return filepath.Join(appdata, "Mozilla", "Firefox"), nil
	default:
		return "", fmt.Errorf("profile: unsupported GOOS %q", runtime.GOOS)
	}
}

// Discover reads profiles.ini under dir (typically the result of
// DefaultProfilesDir) and returns all profiles plus the unambiguous default,
// or nil for the default when the choice is ambiguous.
//
// The "default" is determined first from any [Install...] section's `Default=`
// field (the modern mechanism), then falls back to a [ProfileN] section's
// `Default=1` flag (the legacy mechanism).
func Discover(dir string) (defaultEntry *Entry, all []Entry, err error) {
	iniPath := filepath.Join(dir, "profiles.ini")
	f, err := os.Open(iniPath)
	if err != nil {
		return nil, nil, fmt.Errorf("profile: open %s: %w", iniPath, err)
	}
	defer f.Close()

	sections, err := parseINI(f)
	if err != nil {
		return nil, nil, err
	}

	// Collect profile sections.
	type rawProfile struct {
		name       string
		path       string
		isRelative bool
		legacyDef  bool
	}
	var profiles []rawProfile
	for _, s := range sections {
		if !strings.HasPrefix(s.name, "Profile") {
			continue
		}
		profiles = append(profiles, rawProfile{
			name:       s.values["Name"],
			path:       s.values["Path"],
			isRelative: s.values["IsRelative"] == "1",
			legacyDef:  s.values["Default"] == "1",
		})
	}

	// Collect Install sections' Default= values.
	var installDefaults []string
	for _, s := range sections {
		if !strings.HasPrefix(s.name, "Install") {
			continue
		}
		if v := s.values["Default"]; v != "" {
			installDefaults = append(installDefaults, v)
		}
	}

	// Materialise all profiles with absolute paths.
	for _, p := range profiles {
		path := p.path
		if p.isRelative {
			path = filepath.Join(dir, path)
		}
		all = append(all, Entry{Name: p.name, Path: path})
	}
	if len(all) == 0 {
		return nil, nil, errors.New("profile: no profiles found in profiles.ini")
	}

	// Resolve the default.
	if len(installDefaults) == 1 {
		want := installDefaults[0]
		// installDefaults entries reference Path (the relative or absolute form).
		for i, p := range profiles {
			if p.path == want {
				return &all[i], all, nil
			}
		}
	}
	// Fall back to legacy Default=1 flag.
	var legacyMatches []int
	for i, p := range profiles {
		if p.legacyDef {
			legacyMatches = append(legacyMatches, i)
		}
	}
	if len(legacyMatches) == 1 {
		return &all[legacyMatches[0]], all, nil
	}
	if len(profiles) == 1 {
		return &all[0], all, nil
	}
	return nil, all, nil
}

type iniSection struct {
	name   string
	values map[string]string
}

func parseINI(r *os.File) ([]iniSection, error) {
	var sections []iniSection
	var current *iniSection
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			name := strings.Trim(line, "[]")
			sections = append(sections, iniSection{name: name, values: map[string]string{}})
			current = &sections[len(sections)-1]
			continue
		}
		if current == nil {
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			continue
		}
		key := strings.TrimSpace(line[:eq])
		value := strings.TrimSpace(line[eq+1:])
		current.values[key] = value
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("profile: parse profiles.ini: %w", err)
	}
	return sections, nil
}
