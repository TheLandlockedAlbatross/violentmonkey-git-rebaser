package userscript

import (
	"net/url"
	"regexp"
	"strings"
)

// repoFields lists header directive names that commonly hold the repo URL,
// in priority order. The first field that yields a parseable github.com URL
// wins.
var repoFields = []string{
	"homepageURL", "homepage", "source", "supportURL", "updateURL",
	"downloadURL", "namespace", "icon", "license",
}

var (
	rawGitHubHost = regexp.MustCompile(`(?i)^(raw\.)?github(?:usercontent)?\.com$`)
	urlRe         = regexp.MustCompile(`https?://[^\s<>"']+`)
)

// ExtractGitHubRepo searches the header for the first value that looks like a
// GitHub repository URL and returns it in `https://github.com/<owner>/<name>`
// canonical form. Returns "" when no candidate is found.
//
// Recognised forms:
//   - https://github.com/owner/repo
//   - https://github.com/owner/repo/tree/branch/...
//   - https://github.com/owner/repo/blob/branch/path  (e.g. embedded in @license)
//   - https://raw.githubusercontent.com/owner/repo/...
//   - http(s)://owner.github.io/repo/... (treated as github.com/owner/repo)
//
// Field values are scanned for URLs rather than parsed wholesale, so a field
// like `@license MIT; https://github.com/owner/repo/blob/master/LICENSE` still
// yields the expected repo.
func (h *Header) ExtractGitHubRepo() string {
	for _, fn := range repoFields {
		for _, v := range h.All(fn) {
			if r := scanForRepo(v); r != "" {
				return r
			}
		}
	}
	// Fall back to a full sweep across every field. Catches non-standard
	// directive names that still embed a github URL.
	for _, f := range h.Fields {
		if r := scanForRepo(f.Value); r != "" {
			return r
		}
	}
	return ""
}

// scanForRepo extracts every http(s) URL from s and returns the first one
// that resolves to a GitHub owner/repo pair.
func scanForRepo(s string) string {
	if s == "" {
		return ""
	}
	for _, raw := range urlRe.FindAllString(s, -1) {
		raw = strings.TrimRight(raw, ".,;:)]}")
		if r := parseGitHubURL(raw); r != "" {
			return r
		}
	}
	// Also try the raw string directly; covers `https://github.com/o/r` with
	// no surrounding text where urlRe still matched.
	return parseGitHubURL(strings.TrimSpace(s))
}

func parseGitHubURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	switch {
	case rawGitHubHost.MatchString(host):
		if len(parts) >= 2 && parts[0] != "" && parts[1] != "" {
			return "https://github.com/" + parts[0] + "/" + stripGitSuffix(parts[1])
		}
	case strings.HasSuffix(host, ".github.io"):
		owner := strings.TrimSuffix(host, ".github.io")
		if owner != "" && len(parts) >= 1 && parts[0] != "" {
			return "https://github.com/" + owner + "/" + stripGitSuffix(parts[0])
		}
	}
	return ""
}

func stripGitSuffix(s string) string {
	return strings.TrimSuffix(s, ".git")
}
