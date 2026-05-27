package github

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseRepo(t *testing.T) {
	cases := []struct {
		in        string
		wantOwner string
		wantName  string
		wantErr   bool
	}{
		{"owner/repo", "owner", "repo", false},
		{"owner/repo/", "owner", "repo", false},
		{"https://github.com/owner/repo", "owner", "repo", false},
		{"https://github.com/owner/repo.git", "owner", "repo", false},
		{"http://github.com/owner/repo", "owner", "repo", false},
		{"justoneword", "", "", true},
		{"", "", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.in, func(t *testing.T) {
			got, err := ParseRepo(tc.in)
			if tc.wantErr {
				if err == nil {
					t.Errorf("expected error, got %+v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseRepo: %v", err)
			}
			if got.Owner != tc.wantOwner || got.Name != tc.wantName {
				t.Errorf("got %s/%s, want %s/%s", got.Owner, got.Name, tc.wantOwner, tc.wantName)
			}
		})
	}
}

func TestListReleases_PrefersReleasesAPI(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/releases"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[
				{"tag_name":"v2.0.0","prerelease":false,"published_at":"2026-05-01T00:00:00Z"},
				{"tag_name":"v1.5.0","prerelease":true, "published_at":"2026-04-01T00:00:00Z"}
			]`))
		case strings.HasSuffix(r.URL.Path, "/tags"):
			t.Errorf("tags API should not have been called when releases exist")
			w.Write([]byte(`[]`))
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := NewClient()
	c.APIBase = srv.URL
	rels, err := c.ListReleases(Repo{"owner", "repo"})
	if err != nil {
		t.Fatalf("ListReleases: %v", err)
	}
	if len(rels) != 2 {
		t.Fatalf("got %d releases, want 2", len(rels))
	}
	if rels[0].Tag != "v2.0.0" || !rels[0].IsRelease || rels[0].Prerelease {
		t.Errorf("rel[0]: %+v", rels[0])
	}
	if !rels[1].Prerelease {
		t.Errorf("rel[1] should be prerelease: %+v", rels[1])
	}
}

func TestListReleases_FallsBackToTagsAPI(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/releases"):
			_, _ = w.Write([]byte(`[]`))
		case strings.HasSuffix(r.URL.Path, "/tags"):
			_, _ = w.Write([]byte(`[{"name":"1.0.1"},{"name":"1.0.0"}]`))
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
		}
	}))
	defer srv.Close()

	c := NewClient()
	c.APIBase = srv.URL
	rels, err := c.ListReleases(Repo{"owner", "repo"})
	if err != nil {
		t.Fatalf("ListReleases: %v", err)
	}
	if len(rels) != 2 || rels[0].Tag != "1.0.1" || rels[0].IsRelease {
		t.Errorf("got %+v", rels)
	}
}

func TestLatestStableTag_SkipsPrereleases(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/releases"):
			_, _ = w.Write([]byte(`[
				{"tag_name":"v2.0.0-beta","prerelease":true},
				{"tag_name":"v1.9.0","prerelease":false}
			]`))
		}
	}))
	defer srv.Close()

	c := NewClient()
	c.APIBase = srv.URL
	tag, err := c.LatestStableTag(Repo{"owner", "repo"})
	if err != nil {
		t.Fatalf("LatestStableTag: %v", err)
	}
	if tag != "v1.9.0" {
		t.Errorf("got %q, want v1.9.0", tag)
	}
}

func TestFetchRaw(t *testing.T) {
	want := "// ==UserScript==\n// @name Test\n// ==/UserScript==\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wantPath := "/owner/repo/v1.0.0/path/to/script.user.js"
		if r.URL.Path != wantPath {
			t.Errorf("got path %q, want %q", r.URL.Path, wantPath)
		}
		_, _ = w.Write([]byte(want))
	}))
	defer srv.Close()

	c := NewClient()
	c.RawBase = srv.URL
	got, err := c.FetchRaw(Repo{"owner", "repo"}, "v1.0.0", "path/to/script.user.js")
	if err != nil {
		t.Fatalf("FetchRaw: %v", err)
	}
	if string(got) != want {
		t.Errorf("body mismatch:\ngot  %q\nwant %q", string(got), want)
	}
}

func TestFetchRaw_404(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer srv.Close()
	c := NewClient()
	c.RawBase = srv.URL
	_, err := c.FetchRaw(Repo{"owner", "repo"}, "missing", "x")
	if err == nil {
		t.Fatal("expected error on 404")
	}
	if !strings.Contains(err.Error(), "404") {
		t.Errorf("error should mention status code: %v", err)
	}
}
