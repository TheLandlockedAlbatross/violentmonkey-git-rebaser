package profile

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// makeProfile builds a minimal fake Firefox profile directory and returns its path.
// markers controls which marker files are created; addons is written into
// extensions.json when extensions=true.
type addonFixture struct {
	ID      string
	Name    string
	Version string
	Active  bool
	Type    string
}

func makeProfile(t *testing.T, prefs, extensions bool, addons []addonFixture) string {
	t.Helper()
	dir := t.TempDir()
	if prefs {
		if err := os.WriteFile(filepath.Join(dir, "prefs.js"), []byte("// prefs\n"), 0o644); err != nil {
			t.Fatalf("write prefs.js: %v", err)
		}
	}
	if extensions {
		body := extensionsFile{}
		for _, a := range addons {
			entry := addonEntry{
				ID:      a.ID,
				Version: a.Version,
				Active:  a.Active,
				Type:    a.Type,
			}
			entry.DefaultLocale.Name = a.Name
			body.Addons = append(body.Addons, entry)
		}
		b, _ := json.Marshal(body)
		if err := os.WriteFile(filepath.Join(dir, "extensions.json"), b, 0o644); err != nil {
			t.Fatalf("write extensions.json: %v", err)
		}
	}
	return dir
}

func TestValidate_NonexistentPath(t *testing.T) {
	_, err := Validate("/this/path/does/not/exist")
	if err == nil {
		t.Fatal("expected error for nonexistent path")
	}
}

func TestValidate_NotADirectory(t *testing.T) {
	f := filepath.Join(t.TempDir(), "afile")
	_ = os.WriteFile(f, []byte("x"), 0o644)
	_, err := Validate(f)
	if err == nil {
		t.Fatal("expected error when path is a file")
	}
}

func TestValidate_NotAProfile(t *testing.T) {
	dir := t.TempDir() // empty, no markers
	_, err := Validate(dir)
	if !errors.Is(err, ErrNotProfile) {
		t.Errorf("got %v, want ErrNotProfile", err)
	}
}

func TestValidate_PrefsButNoExtensionsJson(t *testing.T) {
	dir := makeProfile(t, true /*prefs*/, false /*extensions*/, nil)
	_, err := Validate(dir)
	if !errors.Is(err, ErrVMNotInstalled) {
		t.Errorf("got %v, want ErrVMNotInstalled", err)
	}
}

func TestValidate_VMNotInstalled(t *testing.T) {
	dir := makeProfile(t, true, true, []addonFixture{
		{ID: "{some-other-addon}", Name: "Other Addon", Version: "1.0", Active: true, Type: "extension"},
	})
	_, err := Validate(dir)
	if !errors.Is(err, ErrVMNotInstalled) {
		t.Errorf("got %v, want ErrVMNotInstalled", err)
	}
}

func TestValidate_VMByName(t *testing.T) {
	dir := makeProfile(t, true, true, []addonFixture{
		{ID: "{some-other-addon}", Name: "Other Addon", Version: "1.0", Active: true, Type: "extension"},
		{ID: "{aecec67f-0d10-4fa7-b7c7-609a2db280cf}", Name: "Violentmonkey", Version: "2.37.0", Active: true, Type: "extension"},
	})
	info, err := Validate(dir)
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if info.VMVersion != "2.37.0" {
		t.Errorf("VMVersion: got %q", info.VMVersion)
	}
	if info.VMAddonID != CanonicalVMAddonID {
		t.Errorf("VMAddonID: got %q", info.VMAddonID)
	}
	if !info.VMActive {
		t.Errorf("VMActive: got false, want true")
	}
}

func TestValidate_VMByIDDespiteRenamedDefaultLocale(t *testing.T) {
	dir := makeProfile(t, true, true, []addonFixture{
		{ID: CanonicalVMAddonID, Name: "Renamed Locally", Version: "2.99.0", Active: true, Type: "extension"},
	})
	info, err := Validate(dir)
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if info.VMVersion != "2.99.0" {
		t.Errorf("VMVersion: got %q", info.VMVersion)
	}
}

func TestValidate_NameMatchIsCaseInsensitive(t *testing.T) {
	dir := makeProfile(t, true, true, []addonFixture{
		{ID: "{x}", Name: "violentmonkey", Version: "2.0.0", Active: true, Type: "extension"},
	})
	info, err := Validate(dir)
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if info.VMVersion != "2.0.0" {
		t.Errorf("VMVersion: got %q", info.VMVersion)
	}
}

func TestValidate_SkipsNonExtensions(t *testing.T) {
	dir := makeProfile(t, true, true, []addonFixture{
		{ID: "{theme-id}", Name: "Violentmonkey", Version: "x", Active: true, Type: "theme"},
		{ID: "{ext-id}", Name: "Violentmonkey", Version: "real", Active: true, Type: "extension"},
	})
	info, err := Validate(dir)
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if info.VMVersion != "real" {
		t.Errorf("VMVersion: got %q (picked the theme by mistake?)", info.VMVersion)
	}
}
