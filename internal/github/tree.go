package github

import (
	"encoding/json"
	"fmt"
	"strings"
)

// TreeEntry is one file or directory in a repository tree.
type TreeEntry struct {
	Path string
	Type string // "blob" or "tree"
	Size int
	SHA  string
}

// ListTree returns all blob entries under the repository at ref, recursively.
// ref may be a tag, branch, or commit SHA. The trees API truncates very large
// trees; in that case Truncated is true and only a partial list is returned.
type TreeListing struct {
	Entries   []TreeEntry
	Truncated bool
}

type apiTreeResponse struct {
	Tree      []apiTreeEntry `json:"tree"`
	Truncated bool           `json:"truncated"`
}

type apiTreeEntry struct {
	Path string `json:"path"`
	Type string `json:"type"`
	Size int    `json:"size"`
	SHA  string `json:"sha"`
}

// ListTree calls the recursive trees API. The ref parameter can be a tag,
// branch, or any other commit-ish.
func (c *Client) ListTree(repo Repo, ref string) (*TreeListing, error) {
	u := fmt.Sprintf("%s/repos/%s/%s/git/trees/%s?recursive=1", c.APIBase, repo.Owner, repo.Name, ref)
	body, err := c.getJSON(u)
	if err != nil {
		return nil, err
	}
	var raw apiTreeResponse
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("github: decode tree: %w", err)
	}
	out := &TreeListing{Truncated: raw.Truncated}
	for _, e := range raw.Tree {
		out.Entries = append(out.Entries, TreeEntry{
			Path: e.Path,
			Type: e.Type,
			Size: e.Size,
			SHA:  e.SHA,
		})
	}
	return out, nil
}

// FindUserScripts returns paths under the repo at ref that end in `.user.js`.
// Built on top of ListTree.
func (c *Client) FindUserScripts(repo Repo, ref string) ([]string, error) {
	t, err := c.ListTree(repo, ref)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range t.Entries {
		if e.Type != "blob" {
			continue
		}
		if strings.HasSuffix(strings.ToLower(e.Path), ".user.js") {
			out = append(out, e.Path)
		}
	}
	return out, nil
}
