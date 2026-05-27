package userscript

import (
	"errors"
	"strings"
	"testing"
)

func TestParse_Wellformed(t *testing.T) {
	src := `// ==UserScript==
// @name         Sample Userscript
// @version      1.2.3
// @namespace    sample.example
// @include      https://example.com/*
// @include      https://example.org/*
// @grant        GM.openInTab
// ==/UserScript==

(function() {})();
`
	h, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if h.Name != "Sample Userscript" {
		t.Errorf("Name: got %q", h.Name)
	}
	if h.Version != "1.2.3" {
		t.Errorf("Version: got %q", h.Version)
	}
	if h.Namespace != "sample.example" {
		t.Errorf("Namespace: got %q", h.Namespace)
	}
	includes := h.All("include")
	want := []string{"https://example.com/*", "https://example.org/*"}
	if len(includes) != 2 || includes[0] != want[0] || includes[1] != want[1] {
		t.Errorf("includes: got %v, want %v", includes, want)
	}
	if h.Get("grant") != "GM.openInTab" {
		t.Errorf("grant: got %q", h.Get("grant"))
	}
}

func TestParse_NoHeader(t *testing.T) {
	_, err := Parse([]byte("just some\nrandom\ntext\n"))
	if !errors.Is(err, ErrNoHeader) {
		t.Errorf("expected ErrNoHeader, got %v", err)
	}
}

func TestParse_MissingFields(t *testing.T) {
	src := `// ==UserScript==
// @name         OnlyName
// ==/UserScript==
`
	h, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if h.Name != "OnlyName" {
		t.Errorf("Name: got %q", h.Name)
	}
	if h.Version != "" || h.Namespace != "" {
		t.Errorf("expected empty Version and Namespace; got %q / %q", h.Version, h.Namespace)
	}
}

func TestParse_ToleratesCommentLinesAndLeadingWhitespace(t *testing.T) {
	src := `some preamble
// this is just a comment
// ==UserScript==
//   @name         Indented Name
// not a directive
//    @version    9.9.9
// ==/UserScript==
`
	h, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if h.Name != "Indented Name" {
		t.Errorf("Name: got %q", h.Name)
	}
	if h.Version != "9.9.9" {
		t.Errorf("Version: got %q", h.Version)
	}
}

func TestParse_TruncatedHeaderReturnsPartial(t *testing.T) {
	// File ends mid-header (no closing marker). Parser should return what it has.
	src := `// ==UserScript==
// @name         Truncated
// @version      0.0.1
`
	h, err := Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if h.Name != "Truncated" || h.Version != "0.0.1" {
		t.Errorf("got Name=%q Version=%q", h.Name, h.Version)
	}
}

func TestParse_FieldsInOrder(t *testing.T) {
	src := `// ==UserScript==
// @name         A
// @version      1
// @grant        x
// @grant        y
// ==/UserScript==
`
	h, _ := Parse([]byte(src))
	got := make([]string, 0, len(h.Fields))
	for _, f := range h.Fields {
		got = append(got, f.Name+"="+f.Value)
	}
	want := []string{"name=A", "version=1", "grant=x", "grant=y"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("Fields order: got %v, want %v", got, want)
	}
}
