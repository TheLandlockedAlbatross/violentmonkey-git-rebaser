package github

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestListTree_ParsesEntries(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/git/trees/v1.0.0") {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		if r.URL.Query().Get("recursive") != "1" {
			t.Errorf("recursive not requested")
		}
		_, _ = w.Write([]byte(`{
			"truncated": false,
			"tree": [
				{"path":"README.md","type":"blob","size":100,"sha":"a"},
				{"path":"src","type":"tree","sha":"b"},
				{"path":"src/script.user.js","type":"blob","size":2048,"sha":"c"},
				{"path":"builds/Alt.user.js","type":"blob","size":1024,"sha":"d"}
			]
		}`))
	}))
	defer srv.Close()
	c := NewClient()
	c.APIBase = srv.URL

	tl, err := c.ListTree(Repo{"owner", "repo"}, "v1.0.0")
	if err != nil {
		t.Fatalf("ListTree: %v", err)
	}
	if len(tl.Entries) != 4 {
		t.Errorf("got %d entries, want 4", len(tl.Entries))
	}
	if tl.Truncated {
		t.Errorf("expected Truncated=false")
	}
}

func TestFindUserScripts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{
			"truncated": false,
			"tree": [
				{"path":"README.md","type":"blob"},
				{"path":"src/script.user.js","type":"blob"},
				{"path":"builds/Alt.user.js","type":"blob"},
				{"path":"builds/Alt-beta.user.js","type":"blob"},
				{"path":"builds","type":"tree"}
			]
		}`))
	}))
	defer srv.Close()
	c := NewClient()
	c.APIBase = srv.URL

	paths, err := c.FindUserScripts(Repo{"owner", "repo"}, "main")
	if err != nil {
		t.Fatalf("FindUserScripts: %v", err)
	}
	if len(paths) != 3 {
		t.Errorf("got %d, want 3: %v", len(paths), paths)
	}
	// Verify the tree entry is skipped (it ends in '.user.js' is false anyway, but
	// we want type=blob enforcement).
	for _, p := range paths {
		if !strings.HasSuffix(p, ".user.js") {
			t.Errorf("non-userscript path leaked: %s", p)
		}
	}
}

func TestListTree_Truncated(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"truncated": true, "tree": [{"path":"x","type":"blob"}]}`))
	}))
	defer srv.Close()
	c := NewClient()
	c.APIBase = srv.URL
	tl, err := c.ListTree(Repo{"o", "r"}, "x")
	if err != nil {
		t.Fatalf("ListTree: %v", err)
	}
	if !tl.Truncated {
		t.Errorf("expected Truncated=true")
	}
}
