// Package profile validates that a directory path is a Firefox profile and
// that Violentmonkey is installed within it.
//
// Detection is by inspecting the profile's `extensions.json` file (plain JSON,
// written by Firefox's AddonManager). The addon is matched by the
// case-insensitive name "Violentmonkey" or by the canonical Violentmonkey
// addon ID.
package profile

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// CanonicalVMAddonID is the Firefox AMO addon ID for Violentmonkey.
const CanonicalVMAddonID = "{aecec67f-0d10-4fa7-b7c7-609a2db280cf}"

// Info describes a validated Firefox profile.
type Info struct {
	Path      string // canonical absolute path
	VMAddonID string // e.g. "{aecec67f-...}"
	VMVersion string // e.g. "2.37.0"
	VMActive  bool   // true if the addon is currently enabled
}

// ErrNotProfile indicates the path is not a Firefox profile directory.
var ErrNotProfile = errors.New("profile: not a Firefox profile (no extensions.json or prefs.js)")

// ErrVMNotInstalled indicates Violentmonkey is not installed in the profile.
var ErrVMNotInstalled = errors.New("profile: Violentmonkey not installed in profile")

// Validate inspects path and returns a populated Info, or an error explaining
// why the path is not a usable profile for this tool.
func Validate(path string) (*Info, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("profile: resolve path: %w", err)
	}
	st, err := os.Stat(abs)
	if err != nil {
		return nil, fmt.Errorf("profile: stat %q: %w", abs, err)
	}
	if !st.IsDir() {
		return nil, fmt.Errorf("profile: %q is not a directory", abs)
	}

	// Marker check: a Firefox profile always has either prefs.js or
	// extensions.json (and almost always both).
	hasPrefs := fileExists(filepath.Join(abs, "prefs.js"))
	extPath := filepath.Join(abs, "extensions.json")
	hasExt := fileExists(extPath)
	if !hasPrefs && !hasExt {
		return nil, ErrNotProfile
	}

	info := &Info{Path: abs}
	if !hasExt {
		// Profile exists but we cannot enumerate addons. Fail closed:
		// the tool needs to know VM is installed.
		return info, ErrVMNotInstalled
	}

	if err := findViolentmonkey(extPath, info); err != nil {
		return info, err
	}
	return info, nil
}

type extensionsFile struct {
	Addons []addonEntry `json:"addons"`
}

type addonEntry struct {
	ID            string `json:"id"`
	Version       string `json:"version"`
	Active        bool   `json:"active"`
	Type          string `json:"type"`
	DefaultLocale struct {
		Name string `json:"name"`
	} `json:"defaultLocale"`
}

func findViolentmonkey(extPath string, info *Info) error {
	b, err := os.ReadFile(extPath)
	if err != nil {
		return fmt.Errorf("profile: read extensions.json: %w", err)
	}
	var ext extensionsFile
	if err := json.Unmarshal(b, &ext); err != nil {
		return fmt.Errorf("profile: parse extensions.json: %w", err)
	}
	for _, a := range ext.Addons {
		if a.Type != "" && a.Type != "extension" {
			continue
		}
		nameMatch := strings.EqualFold(a.DefaultLocale.Name, "Violentmonkey")
		idMatch := a.ID == CanonicalVMAddonID
		if nameMatch || idMatch {
			info.VMAddonID = a.ID
			info.VMVersion = a.Version
			info.VMActive = a.Active
			return nil
		}
	}
	return ErrVMNotInstalled
}

func fileExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}
