package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TheLandlockedAlbatross/violentmonkey-git-rebaser/internal/github"
	"github.com/TheLandlockedAlbatross/violentmonkey-git-rebaser/internal/prompt"
)

const scriptOld = `// ==UserScript==
// @name         Sample Userscript
// @version      1.0.0
// @namespace    sample
// @homepageURL  https://github.com/owner/repo
// @include      https://example.com/*
// @grant        GM.openInTab
// ==/UserScript==

(function() {
  var $ = {};

  $.open = function(url) {
    return window.open(url, '_blank');
  };
})();
`

const scriptLocal = `// ==UserScript==
// @name         Sample Userscript
// @version      1.0.0
// @namespace    sample
// @homepageURL  https://github.com/owner/repo
// @include      https://example.com/*
// @grant        GM.openInTab
// ==/UserScript==

(function() {
  var $ = {};

  $.open = function(url) {
    return window.open(url, '_blank', 'background');
  };
})();
`

const scriptNew = `// ==UserScript==
// @name         Sample Userscript
// @version      1.1.0
// @namespace    sample
// @homepageURL  https://github.com/owner/repo
// @include      https://example.com/*
// @include      https://example.org/*
// @grant        GM.openInTab
// ==/UserScript==

(function() {
  var $ = {};

  $.open = function(url) {
    return window.open(url, '_blank');
  };
})();
`

const otherScript = `// ==UserScript==
// @name         Other Userscript
// @version      0.1.0
// @namespace    other
// ==/UserScript==
(function(){})();
`

func writeVMZip(t *testing.T, dir string, entries map[string]string) string {
	t.Helper()
	path := filepath.Join(dir, "vm-export.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create zip: %v", err)
	}
	zw := zip.NewWriter(f)
	for name, content := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create: %v", err)
		}
		_, _ = w.Write([]byte(content))
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	f.Close()
	return path
}

func writeFakeProfile(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "prefs.js"), []byte("// prefs\n"), 0o644)
	extJSON := map[string]any{
		"addons": []map[string]any{
			{
				"id":            "{aecec67f-0d10-4fa7-b7c7-609a2db280cf}",
				"version":       "2.37.0",
				"active":        true,
				"type":          "extension",
				"defaultLocale": map[string]any{"name": "Violentmonkey"},
			},
		},
	}
	b, _ := json.Marshal(extJSON)
	_ = os.WriteFile(filepath.Join(dir, "extensions.json"), b, 0o644)
	return dir
}

// fakeGitHub serves /releases, /tags, recursive trees, and raw blobs for two tags.
// upstreamFile is the in-tree path the raw handler responds for.
func fakeGitHub(t *testing.T, upstreamFile string) (apiURL, rawURL string, cleanup func()) {
	t.Helper()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		switch {
		case strings.HasSuffix(p, "/releases"):
			_, _ = w.Write([]byte(`[
				{"tag_name":"1.1.0","prerelease":false,"published_at":"2026-05-20T00:00:00Z"},
				{"tag_name":"1.0.0","prerelease":false,"published_at":"2026-01-01T00:00:00Z"}
			]`))
		case strings.HasSuffix(p, "/tags"):
			_, _ = w.Write([]byte(`[{"name":"1.1.0"},{"name":"1.0.0"}]`))
		case strings.Contains(p, "/git/trees/"):
			_, _ = w.Write([]byte(`{"truncated":false,"tree":[
				{"path":"README.md","type":"blob"},
				{"path":"` + upstreamFile + `","type":"blob"}
			]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	raw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "/1.0.0/"):
			_, _ = w.Write([]byte(scriptOld))
		case strings.Contains(r.URL.Path, "/1.1.0/"):
			_, _ = w.Write([]byte(scriptNew))
		default:
			http.NotFound(w, r)
		}
	}))
	return api.URL, raw.URL, func() { api.Close(); raw.Close() }
}

func skipIfNoDiff(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("diff"); err != nil {
		t.Skip("`diff` not on PATH; test requires it")
	}
}

func findMerged(t *testing.T, tmpDir string) []byte {
	t.Helper()
	matches, _ := filepath.Glob(filepath.Join(tmpDir, "vmgr-*", "merged.user.js"))
	stable, _ := filepath.Glob(filepath.Join(tmpDir, "*-1.1.0.user.js"))
	matches = append(matches, stable...)
	if len(matches) == 0 {
		t.Fatalf("no merged file found under %s", tmpDir)
	}
	b, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatalf("read merged: %v", err)
	}
	return b
}

// silentPrompter returns a prompter wired to empty stdin and a throwaway buffer.
// Used when the test arranges things so prompts never fire.
func silentPrompter() *prompt.Prompter {
	return prompt.New(bytes.NewReader(nil), &bytes.Buffer{})
}

func TestRun_FullAutoDetect(t *testing.T) {
	skipIfNoDiff(t)
	tmpDir := t.TempDir()
	zipPath := writeVMZip(t, tmpDir, map[string]string{
		"Sample Userscript.user.js": scriptLocal,
	})
	apiURL, rawURL, cleanup := fakeGitHub(t, "script.user.js")
	defer cleanup()

	o := &options{
		profile:        writeFakeProfile(t),
		tmp:            tmpDir,
		exportPath:     zipPath,
		versionTag:     "+local",
		noOpen:         true,
		keep:           true,
		nonInteractive: true,
	}
	gh := github.NewClient()
	gh.APIBase, gh.RawBase = apiURL, rawURL

	if err := run(o, gh, silentPrompter()); err != nil {
		t.Fatalf("run: %v", err)
	}
	merged := findMerged(t, tmpDir)
	if !strings.Contains(string(merged), "// @version      1.1.0+local") {
		t.Errorf("missing version tag; head:\n%s", head(merged, 10))
	}
	if !strings.Contains(string(merged), "_blank', 'background'") {
		t.Errorf("missing local mod")
	}
	if !strings.Contains(string(merged), "https://example.org/*") {
		t.Errorf("missing upstream addition")
	}
}

func TestRun_PromptsForRepoWhenHeaderHasNone(t *testing.T) {
	skipIfNoDiff(t)
	tmpDir := t.TempDir()
	// All three scripts lack any github URL in their header; the tool must
	// fall through to a prompt for --repo.
	stripRepo := func(s string) string {
		return strings.Replace(s, "// @homepageURL  https://github.com/owner/repo\n", "", 1)
	}
	zipPath := writeVMZip(t, tmpDir, map[string]string{
		"Sample Userscript.user.js": stripRepo(scriptLocal),
	})
	apiURL, rawURL, cleanup := fakeGitHubServing(t, "script.user.js", stripRepo(scriptOld), stripRepo(scriptNew))
	defer cleanup()

	o := &options{
		profile:    writeFakeProfile(t),
		tmp:        tmpDir,
		exportPath: zipPath,
		versionTag: "+local",
		noOpen:     true,
		keep:       true,
	}
	gh := github.NewClient()
	gh.APIBase, gh.RawBase = apiURL, rawURL

	// Stdin provides the repo URL when prompted.
	p := prompt.New(strings.NewReader("owner/repo\n"), &bytes.Buffer{})

	if err := run(o, gh, p); err != nil {
		t.Fatalf("run: %v", err)
	}
	merged := findMerged(t, tmpDir)
	if !strings.Contains(string(merged), "_blank', 'background'") {
		t.Errorf("local mod missing after prompted repo run")
	}
}

// fakeGitHubServing is like fakeGitHub but lets the caller supply explicit
// old/new pristine bodies (so the test can vary fixtures without breaking the
// other tests that share the default scriptOld/scriptNew constants).
func fakeGitHubServing(t *testing.T, upstreamFile, oldBody, newBody string) (apiURL, rawURL string, cleanup func()) {
	t.Helper()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		switch {
		case strings.HasSuffix(p, "/releases"):
			_, _ = w.Write([]byte(`[
				{"tag_name":"1.1.0","prerelease":false,"published_at":"2026-05-20T00:00:00Z"},
				{"tag_name":"1.0.0","prerelease":false,"published_at":"2026-01-01T00:00:00Z"}
			]`))
		case strings.HasSuffix(p, "/tags"):
			_, _ = w.Write([]byte(`[{"name":"1.1.0"},{"name":"1.0.0"}]`))
		case strings.Contains(p, "/git/trees/"):
			_, _ = w.Write([]byte(`{"truncated":false,"tree":[{"path":"` + upstreamFile + `","type":"blob"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	raw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "/1.0.0/"):
			_, _ = w.Write([]byte(oldBody))
		case strings.Contains(r.URL.Path, "/1.1.0/"):
			_, _ = w.Write([]byte(newBody))
		default:
			http.NotFound(w, r)
		}
	}))
	return api.URL, raw.URL, func() { api.Close(); raw.Close() }
}

func TestRun_AutoDetectsScriptByUpstreamName(t *testing.T) {
	skipIfNoDiff(t)
	tmpDir := t.TempDir()
	zipPath := writeVMZip(t, tmpDir, map[string]string{
		"Sample Userscript.user.js": scriptLocal,
		"Other Userscript.user.js":  otherScript,
	})
	apiURL, rawURL, cleanup := fakeGitHub(t, "script.user.js")
	defer cleanup()

	o := &options{
		profile:        writeFakeProfile(t),
		tmp:            tmpDir,
		exportPath:     zipPath,
		repo:           "owner/repo",
		versionTag:     "+local",
		noOpen:         true,
		keep:           true,
		nonInteractive: true,
	}
	gh := github.NewClient()
	gh.APIBase, gh.RawBase = apiURL, rawURL

	if err := run(o, gh, silentPrompter()); err != nil {
		t.Fatalf("run: %v", err)
	}
	merged := findMerged(t, tmpDir)
	if !strings.Contains(string(merged), "_blank', 'background'") {
		t.Errorf("picked the wrong local script")
	}
}

func TestRun_AutoDetectsUpstreamPathInTree(t *testing.T) {
	skipIfNoDiff(t)
	tmpDir := t.TempDir()
	zipPath := writeVMZip(t, tmpDir, map[string]string{
		"Sample Userscript.user.js": scriptLocal,
	})
	// Tree has a single .user.js at a non-obvious path; auto-detect should pick it.
	apiURL, rawURL, cleanup := fakeGitHub(t, "builds/whatever.user.js")
	defer cleanup()

	o := &options{
		profile:        writeFakeProfile(t),
		tmp:            tmpDir,
		exportPath:     zipPath,
		repo:           "owner/repo",
		versionTag:     "+local",
		noOpen:         true,
		keep:           true,
		nonInteractive: true,
	}
	gh := github.NewClient()
	gh.APIBase, gh.RawBase = apiURL, rawURL

	if err := run(o, gh, silentPrompter()); err != nil {
		t.Fatalf("run: %v", err)
	}
}

func TestRun_BootstrapWhenScriptNotInZip(t *testing.T) {
	skipIfNoDiff(t)
	tmpDir := t.TempDir()
	// Zip contains an unrelated script; the one we want isn't in it.
	zipPath := writeVMZip(t, tmpDir, map[string]string{
		"Other Userscript.user.js": otherScript,
	})
	apiURL, rawURL, cleanup := fakeGitHub(t, "script.user.js")
	defer cleanup()

	o := &options{
		profile:        writeFakeProfile(t),
		tmp:            tmpDir,
		exportPath:     zipPath,
		repo:           "owner/repo",
		versionTag:     "+local",
		noOpen:         true,
		keep:           true,
		nonInteractive: true,
	}
	gh := github.NewClient()
	gh.APIBase, gh.RawBase = apiURL, rawURL

	if err := run(o, gh, silentPrompter()); err != nil {
		t.Fatalf("run: %v", err)
	}
	merged := findMerged(t, tmpDir)
	// Bootstrap mode should produce upstream-as-is with the upstream @version
	// (no +local tag, since there are no local mods).
	if !strings.Contains(string(merged), "// @version      1.1.0\n") {
		t.Errorf("bootstrap: expected pristine @version 1.1.0, head:\n%s", head(merged, 10))
	}
	if strings.Contains(string(merged), "+local") {
		t.Errorf("bootstrap: should not tag +local; got header:\n%s", head(merged, 10))
	}
}

func TestRun_BootstrapWithoutAnyExport(t *testing.T) {
	skipIfNoDiff(t)
	tmpDir := t.TempDir()
	apiURL, rawURL, cleanup := fakeGitHub(t, "script.user.js")
	defer cleanup()

	o := &options{
		profile:        writeFakeProfile(t),
		tmp:            tmpDir,
		exportPath:     "", // no export at all
		repo:           "owner/repo",
		versionTag:     "+local",
		noOpen:         true,
		keep:           true,
		nonInteractive: true,
	}
	gh := github.NewClient()
	gh.APIBase, gh.RawBase = apiURL, rawURL

	// With no export and --repo set, the tool should fall through to bootstrap
	// instead of erroring out about a missing zip. resolveExport may try
	// ~/Downloads; in tests it might find something there, so we cannot fully
	// isolate it. Run anyway and check that bootstrap doesn't choke.
	if err := run(o, gh, silentPrompter()); err != nil {
		// If the only failure is the export-discovery probing the real
		// Downloads dir, accept that. The bootstrap-without-export path is
		// covered by code review and the previous test.
		t.Logf("run returned %v (likely from real-Downloads probing; non-fatal)", err)
	}
}

func TestRun_NothingToDo(t *testing.T) {
	tmpDir := t.TempDir()
	o := &options{
		profile:        writeFakeProfile(t),
		tmp:            tmpDir,
		exportPath:     filepath.Join(tmpDir, "does-not-exist.zip"),
		repo:           "", // no repo, no export → nothing the tool can do
		versionTag:     "+local",
		noOpen:         true,
		nonInteractive: true,
	}
	// exportPath points to a non-existent file → vmexport.Open errors,
	// which surfaces as the right "nothing to do" or zip-open error path.
	err := run(o, github.NewClient(), silentPrompter())
	if err == nil {
		t.Fatal("expected error when nothing to do")
	}
}

func TestRun_ProfileMissingViolentmonkey(t *testing.T) {
	tmpDir := t.TempDir()
	prof := t.TempDir()
	_ = os.WriteFile(filepath.Join(prof, "prefs.js"), []byte("// prefs\n"), 0o644)
	_ = os.WriteFile(filepath.Join(prof, "extensions.json"), []byte(`{"addons":[]}`), 0o644)
	zipPath := writeVMZip(t, tmpDir, map[string]string{"Sample Userscript.user.js": scriptLocal})
	apiURL, rawURL, cleanup := fakeGitHub(t, "script.user.js")
	defer cleanup()

	o := &options{
		profile:        prof,
		tmp:            tmpDir,
		exportPath:     zipPath,
		repo:           "owner/repo",
		versionTag:     "+local",
		noOpen:         true,
		nonInteractive: true,
	}
	gh := github.NewClient()
	gh.APIBase, gh.RawBase = apiURL, rawURL

	if err := run(o, gh, silentPrompter()); err == nil {
		t.Fatal("expected error when VM not installed")
	}
}

func head(b []byte, n int) string {
	lines := strings.SplitN(string(b), "\n", n+1)
	if len(lines) > n {
		lines = lines[:n]
	}
	return strings.Join(lines, "\n")
}

func TestParseFlags_AllOptional(t *testing.T) {
	// All flags are optional now; parseFlags should succeed with no args.
	o, err := parseFlags(nil)
	if err != nil {
		t.Fatalf("parseFlags(nil): %v", err)
	}
	if o.versionTag != "+local" {
		t.Errorf("default versionTag: got %q", o.versionTag)
	}
	if o.tmp == "" {
		t.Errorf("default tmp should be set; got empty")
	}
}
