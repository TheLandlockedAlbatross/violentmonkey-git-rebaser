package vmexport

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TheLandlockedAlbatross/violentmonkey-git-rebaser/internal/userscript"
)

// makeZip builds a zip file with the given entries and returns its path.
func makeZip(t *testing.T, entries map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "export.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	zw := zip.NewWriter(f)
	for name, content := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %q: %v", name, err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatalf("zip write %q: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("file close: %v", err)
	}
	return path
}

const sampleScriptA = `// ==UserScript==
// @name         Sample A
// @version      1.0.0
// @namespace    sample
// ==/UserScript==
(function(){})();
`

const sampleScriptB = `// ==UserScript==
// @name         Sample B
// @version      2.0.0
// @namespace    sample
// ==/UserScript==
(function(){})();
`

func mustParse(t *testing.T, src string) *userscript.Header {
	t.Helper()
	h, err := userscript.Parse([]byte(src))
	if err != nil {
		t.Fatalf("userscript.Parse: %v", err)
	}
	return h
}

func TestOpen_ExtractsUserScripts(t *testing.T) {
	zipPath := makeZip(t, map[string]string{
		"Sample A.user.js": sampleScriptA,
		"Sample B.user.js": sampleScriptB,
		"violentmonkey":    `{"scripts":[]}`,
		"README.txt":       "ignored non-userscript",
	})
	scripts, err := Open(zipPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if len(scripts) != 2 {
		t.Fatalf("got %d scripts, want 2", len(scripts))
	}
	got := map[string]string{}
	for _, s := range scripts {
		got[s.Filename] = s.Header.Name
	}
	if got["Sample A.user.js"] != "Sample A" {
		t.Errorf("Sample A: got %q", got["Sample A.user.js"])
	}
	if got["Sample B.user.js"] != "Sample B" {
		t.Errorf("Sample B: got %q", got["Sample B.user.js"])
	}
}

func TestOpen_SkipsUserJsWithoutHeader(t *testing.T) {
	zipPath := makeZip(t, map[string]string{
		"Sample A.user.js": sampleScriptA,
		"broken.user.js":   "no header here",
		"violentmonkey":    "metadata blob",
	})
	scripts, err := Open(zipPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if len(scripts) != 1 || scripts[0].Header.Name != "Sample A" {
		t.Errorf("got %d scripts, want 1 (Sample A); got %+v", len(scripts), scripts)
	}
}

func TestOpen_PreservesContentBytes(t *testing.T) {
	zipPath := makeZip(t, map[string]string{"Sample A.user.js": sampleScriptA})
	scripts, err := Open(zipPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if !bytes.Equal(scripts[0].Content, []byte(sampleScriptA)) {
		t.Errorf("Content bytes round-trip mismatch")
	}
}

func TestFindByName_Single(t *testing.T) {
	scripts := []Script{
		{Filename: "a", Header: mustParse(t, sampleScriptA)},
		{Filename: "b", Header: mustParse(t, sampleScriptB)},
	}
	got, err := FindByName(scripts, "Sample B")
	if err != nil {
		t.Fatalf("FindByName: %v", err)
	}
	if got.Header.Name != "Sample B" {
		t.Errorf("got %q, want Sample B", got.Header.Name)
	}
}

func TestFindByName_NotFound(t *testing.T) {
	scripts := []Script{
		{Filename: "a", Header: mustParse(t, sampleScriptA)},
	}
	_, err := FindByName(scripts, "Missing")
	if err == nil {
		t.Fatal("expected error for missing name")
	}
	if !strings.Contains(err.Error(), "Sample A") {
		t.Errorf("error should list available names; got %v", err)
	}
}

func TestFindByName_Ambiguous(t *testing.T) {
	scripts := []Script{
		{Filename: "a", Header: mustParse(t, sampleScriptA)},
		{Filename: "b", Header: mustParse(t, sampleScriptA)},
	}
	_, err := FindByName(scripts, "Sample A")
	if err == nil {
		t.Fatal("expected ambiguity error")
	}
}
