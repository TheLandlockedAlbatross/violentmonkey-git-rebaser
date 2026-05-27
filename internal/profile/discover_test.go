package profile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeProfilesIni(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "profiles.ini"), []byte(body), 0o644); err != nil {
		t.Fatalf("write profiles.ini: %v", err)
	}
	return dir
}

func TestDiscover_InstallSectionWins(t *testing.T) {
	dir := writeProfilesIni(t, `
[Profile0]
Name=default-release
IsRelative=1
Default=1
Path=wjx0uxui.default-release

[Profile1]
Name=other
IsRelative=1
Path=other.other

[Install4F96D1932A9F858E]
Default=other.other
Locked=1

[General]
StartWithLastProfile=1
Version=2
`)
	def, all, err := Discover(dir)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if def == nil {
		t.Fatalf("expected unambiguous default")
	}
	if !strings.HasSuffix(def.Path, "/other.other") {
		t.Errorf("Install section ignored; got %q", def.Path)
	}
	if def.Name != "other" {
		t.Errorf("got Name %q, want other", def.Name)
	}
	if len(all) != 2 {
		t.Errorf("got %d profiles, want 2", len(all))
	}
}

func TestDiscover_LegacyDefaultFallback(t *testing.T) {
	dir := writeProfilesIni(t, `
[Profile0]
Name=A
IsRelative=1
Path=a.a

[Profile1]
Name=B
IsRelative=1
Default=1
Path=b.b
`)
	def, _, err := Discover(dir)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if def == nil || def.Name != "B" {
		t.Errorf("got %+v, want default B", def)
	}
}

func TestDiscover_SingleProfileIsDefault(t *testing.T) {
	dir := writeProfilesIni(t, `
[Profile0]
Name=only
IsRelative=1
Path=only.only
`)
	def, all, err := Discover(dir)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if def == nil || def.Name != "only" {
		t.Errorf("single-profile case should be unambiguous; got %+v", def)
	}
	if len(all) != 1 {
		t.Errorf("got %d, want 1 profile", len(all))
	}
}

func TestDiscover_AmbiguousReturnsNilDefault(t *testing.T) {
	dir := writeProfilesIni(t, `
[Profile0]
Name=A
IsRelative=1
Path=a.a

[Profile1]
Name=B
IsRelative=1
Path=b.b
`)
	def, all, err := Discover(dir)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if def != nil {
		t.Errorf("expected nil default, got %+v", def)
	}
	if len(all) != 2 {
		t.Errorf("expected 2 entries, got %d", len(all))
	}
}

func TestDiscover_AbsolutePathHonoured(t *testing.T) {
	dir := writeProfilesIni(t, `
[Profile0]
Name=abs
IsRelative=0
Default=1
Path=/somewhere/else/profile
`)
	def, _, err := Discover(dir)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if def == nil || def.Path != "/somewhere/else/profile" {
		t.Errorf("absolute path not preserved; got %+v", def)
	}
}

func TestDiscover_MissingFileError(t *testing.T) {
	dir := t.TempDir()
	_, _, err := Discover(dir)
	if err == nil {
		t.Fatal("expected error for missing profiles.ini")
	}
}

// TestDiscover_RealWorldShape uses the actual section layout we observed in
// the user's profiles.ini to guard against regression.
func TestDiscover_RealWorldShape(t *testing.T) {
	dir := writeProfilesIni(t, `
[Profile3]
Name=Axiom
IsRelative=1
Path=9z6kg9yw.Axiom

[Install4F96D1932A9F858E]
Default=wjx0uxui.default-release
Locked=1

[Profile1]
Name=default
IsRelative=1
Path=5vjt2lfz.default

[Profile0]
Name=default-release
IsRelative=1
Default=1
Path=wjx0uxui.default-release

[General]
StartWithLastProfile=1
Version=2

[Profile2]
Name=TLA
IsRelative=1
Path=8skt9b1i.TLA
`)
	def, all, err := Discover(dir)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if def == nil || def.Name != "default-release" {
		t.Errorf("expected default-release, got %+v", def)
	}
	if len(all) != 4 {
		t.Errorf("expected 4 profiles, got %d", len(all))
	}
}
