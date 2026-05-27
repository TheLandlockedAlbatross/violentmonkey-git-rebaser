// Package github fetches userscript bytes from a GitHub repository at a given
// tag, and lists available tags or releases for picking a target version.
//
// The package uses unauthenticated requests against the public api.github.com
// and raw.githubusercontent.com endpoints. Rate limits are the same as for
// any anonymous client (60 req/hour at time of writing).
package github

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Client is a GitHub HTTP client.
type Client struct {
	HTTP    *http.Client
	APIBase string // default "https://api.github.com"
	RawBase string // default "https://raw.githubusercontent.com"
}

// NewClient returns a Client with sensible defaults.
func NewClient() *Client {
	return &Client{
		HTTP:    &http.Client{Timeout: 30 * time.Second},
		APIBase: "https://api.github.com",
		RawBase: "https://raw.githubusercontent.com",
	}
}

// Repo identifies a GitHub repository.
type Repo struct {
	Owner string
	Name  string
}

// ParseRepo accepts forms like "owner/repo" or "https://github.com/owner/repo"
// and extracts the Owner/Name pair.
func ParseRepo(s string) (Repo, error) {
	s = strings.TrimSuffix(s, ".git")
	if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
		u, err := url.Parse(s)
		if err != nil {
			return Repo{}, fmt.Errorf("github: parse url %q: %w", s, err)
		}
		s = strings.TrimPrefix(u.Path, "/")
	}
	parts := strings.SplitN(s, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return Repo{}, fmt.Errorf("github: expected owner/repo form, got %q", s)
	}
	parts[1] = strings.TrimSuffix(parts[1], "/")
	return Repo{Owner: parts[0], Name: parts[1]}, nil
}

// String returns the canonical owner/name form.
func (r Repo) String() string { return r.Owner + "/" + r.Name }

// Release describes a tag entry in the version listing.
type Release struct {
	Tag        string
	IsRelease  bool      // true if from /releases, false if synthesised from /tags
	Prerelease bool      // only meaningful when IsRelease == true
	Published  time.Time // zero time if unknown
}

// ListReleases enumerates available versions for repo. It tries, in order,
// the Releases API, then the Tags API. Returns the merged list newest-first.
// Empty result is returned with no error when neither endpoint yields anything.
func (c *Client) ListReleases(repo Repo) ([]Release, error) {
	if rels, err := c.listReleasesAPI(repo); err != nil {
		return nil, err
	} else if len(rels) > 0 {
		return rels, nil
	}
	return c.listTagsAPI(repo)
}

type apiRelease struct {
	TagName     string    `json:"tag_name"`
	Prerelease  bool      `json:"prerelease"`
	PublishedAt time.Time `json:"published_at"`
}

func (c *Client) listReleasesAPI(repo Repo) ([]Release, error) {
	u := fmt.Sprintf("%s/repos/%s/%s/releases?per_page=100", c.APIBase, repo.Owner, repo.Name)
	body, err := c.getJSON(u)
	if err != nil {
		return nil, err
	}
	var raw []apiRelease
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("github: decode releases: %w", err)
	}
	out := make([]Release, 0, len(raw))
	for _, r := range raw {
		out = append(out, Release{
			Tag:        r.TagName,
			IsRelease:  true,
			Prerelease: r.Prerelease,
			Published:  r.PublishedAt,
		})
	}
	return out, nil
}

type apiTag struct {
	Name string `json:"name"`
}

func (c *Client) listTagsAPI(repo Repo) ([]Release, error) {
	u := fmt.Sprintf("%s/repos/%s/%s/tags?per_page=100", c.APIBase, repo.Owner, repo.Name)
	body, err := c.getJSON(u)
	if err != nil {
		return nil, err
	}
	var raw []apiTag
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("github: decode tags: %w", err)
	}
	out := make([]Release, 0, len(raw))
	for _, t := range raw {
		out = append(out, Release{Tag: t.Name})
	}
	return out, nil
}

// FetchRaw downloads the contents of <repo>/<ref>/<path> from raw.githubusercontent.com.
// ref may be a tag, branch, or commit SHA.
func (c *Client) FetchRaw(repo Repo, ref, path string) ([]byte, error) {
	path = strings.TrimPrefix(path, "/")
	u := fmt.Sprintf("%s/%s/%s/%s/%s", c.RawBase, repo.Owner, repo.Name, ref, path)
	return c.getBytes(u)
}

// versionTagRe matches tags that look like real version numbers
// (e.g. 1.2.3, v1.2.3, 1.2.3.4, 1.2.3-rc1). It excludes moving refs like
// "stable", "beta", "main".
var versionTagRe = regexp.MustCompile(`^v?\d+\.\d+`)

// LatestStableTag returns the newest non-prerelease tag whose name looks like
// a version number. The "newest" choice follows the API's own ordering, which
// for tags is commit-date descending. Branch-like refs ("stable", "beta",
// "main") are skipped. Returns an error if no candidate exists.
func (c *Client) LatestStableTag(repo Repo) (string, error) {
	rels, err := c.ListReleases(repo)
	if err != nil {
		return "", err
	}
	for _, r := range rels {
		if r.IsRelease && r.Prerelease {
			continue
		}
		if r.Tag == "" {
			continue
		}
		if !versionTagRe.MatchString(r.Tag) {
			continue
		}
		return r.Tag, nil
	}
	return "", errors.New("github: no stable version-tagged release found")
}

func (c *Client) getJSON(u string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	return c.do(req)
}

func (c *Client) getBytes(u string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	return c.do(req)
}

func (c *Client) do(req *http.Request) ([]byte, error) {
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("github: %s %s: %w", req.Method, req.URL, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("github: read body: %w", err)
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("github: %s %s: %d %s", req.Method, req.URL, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return body, nil
}
