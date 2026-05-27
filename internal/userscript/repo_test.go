package userscript

import "testing"

func mustParse(t *testing.T, src string) *Header {
	t.Helper()
	h, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return h
}

func TestExtractGitHubRepo_HomepageURL(t *testing.T) {
	h := mustParse(t, `// ==UserScript==
// @name         X
// @version      1
// @homepageURL  https://github.com/owner/repo
// ==/UserScript==
`)
	if got := h.ExtractGitHubRepo(); got != "https://github.com/owner/repo" {
		t.Errorf("got %q", got)
	}
}

func TestExtractGitHubRepo_RawGitHubContent(t *testing.T) {
	h := mustParse(t, `// ==UserScript==
// @name         X
// @version      1
// @downloadURL  https://raw.githubusercontent.com/owner/repo/master/script.user.js
// ==/UserScript==
`)
	if got := h.ExtractGitHubRepo(); got != "https://github.com/owner/repo" {
		t.Errorf("got %q", got)
	}
}

func TestExtractGitHubRepo_GitHubPages(t *testing.T) {
	h := mustParse(t, `// ==UserScript==
// @name         X
// @version      1
// @homepageURL  https://owner.github.io/repo/
// ==/UserScript==
`)
	if got := h.ExtractGitHubRepo(); got != "https://github.com/owner/repo" {
		t.Errorf("got %q", got)
	}
}

func TestExtractGitHubRepo_StripsGitSuffix(t *testing.T) {
	h := mustParse(t, `// ==UserScript==
// @name         X
// @source       https://github.com/owner/repo.git
// ==/UserScript==
`)
	if got := h.ExtractGitHubRepo(); got != "https://github.com/owner/repo" {
		t.Errorf("got %q", got)
	}
}

func TestExtractGitHubRepo_PriorityOrder(t *testing.T) {
	// homepageURL comes before downloadURL in priority; should win.
	h := mustParse(t, `// ==UserScript==
// @name         X
// @downloadURL  https://raw.githubusercontent.com/B/repo/master/x.user.js
// @homepageURL  https://github.com/A/repo
// ==/UserScript==
`)
	if got := h.ExtractGitHubRepo(); got != "https://github.com/A/repo" {
		t.Errorf("got %q (priority order broken)", got)
	}
}

func TestExtractGitHubRepo_EmbeddedInLicense(t *testing.T) {
	// Some userscripts only mention their repo URL inside the @license field,
	// e.g. `@license  MIT; https://github.com/owner/repo/blob/master/LICENSE`.
	// The extractor should pull out the github.com/owner/repo bit anyway.
	h := mustParse(t, `// ==UserScript==
// @name         X
// @license      MIT; https://github.com/owner/repo/blob/master/LICENSE
// ==/UserScript==
`)
	if got := h.ExtractGitHubRepo(); got != "https://github.com/owner/repo" {
		t.Errorf("got %q", got)
	}
}

func TestExtractGitHubRepo_EmbeddedURLWithSurroundingPunctuation(t *testing.T) {
	h := mustParse(t, `// ==UserScript==
// @name         X
// @description  See repo at https://github.com/owner/repo,  and the docs.
// ==/UserScript==
`)
	if got := h.ExtractGitHubRepo(); got != "https://github.com/owner/repo" {
		t.Errorf("got %q", got)
	}
}

func TestExtractGitHubRepo_NoGitHub(t *testing.T) {
	h := mustParse(t, `// ==UserScript==
// @name         X
// @homepageURL  https://example.com/about
// ==/UserScript==
`)
	if got := h.ExtractGitHubRepo(); got != "" {
		t.Errorf("got %q, want empty", got)
	}
}

func TestExtractGitHubRepo_MissingFields(t *testing.T) {
	h := mustParse(t, `// ==UserScript==
// @name         X
// ==/UserScript==
`)
	if got := h.ExtractGitHubRepo(); got != "" {
		t.Errorf("got %q, want empty", got)
	}
}
