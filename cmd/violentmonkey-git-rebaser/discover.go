package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/TheLandlockedAlbatross/violentmonkey-git-rebaser/internal/github"
	"github.com/TheLandlockedAlbatross/violentmonkey-git-rebaser/internal/profile"
	"github.com/TheLandlockedAlbatross/violentmonkey-git-rebaser/internal/prompt"
	"github.com/TheLandlockedAlbatross/violentmonkey-git-rebaser/internal/userscript"
	"github.com/TheLandlockedAlbatross/violentmonkey-git-rebaser/internal/vmexport"
)

// resolveProfile decides which Firefox profile to use.
// Precedence: --profile flag > unambiguous default in profiles.ini > prompt.
func resolveProfile(o *options, p *prompt.Prompter) (string, error) {
	if o.profile != "" {
		return o.profile, nil
	}
	dir, err := profile.DefaultProfilesDir()
	if err != nil {
		return "", err
	}
	def, all, err := profile.Discover(dir)
	if err != nil {
		return "", fmt.Errorf("autodetect --profile: %w (pass --profile explicitly)", err)
	}
	if def != nil {
		return def.Path, nil
	}
	// Ambiguous; prompt unless non-interactive.
	if o.nonInteractive {
		return "", errors.New("multiple Firefox profiles found and none marked default; pass --profile")
	}
	labels := make([]string, len(all))
	for i, e := range all {
		labels[i] = fmt.Sprintf("%s  (%s)", e.Name, e.Path)
	}
	idx, err := p.Choice("Multiple Firefox profiles found. Pick one:", labels, -1)
	if err != nil {
		return "", err
	}
	return all[idx].Path, nil
}

// resolveExport decides which VM export-zip to read.
// Precedence: --export flag > newest under ~/Downloads > (when allowMissing
// is false) prompt for path; (when allowMissing is true) return "" with no
// error.
//
// allowMissing=true is used when --repo is set explicitly: a missing export
// is fine because the run will proceed in bootstrap mode (fresh install).
func resolveExport(o *options, p *prompt.Prompter, allowMissing bool) (string, error) {
	if o.exportPath != "" {
		return o.exportPath, nil
	}
	dir, err := vmexport.DefaultDownloadsDir()
	if err == nil {
		candidates, _ := vmexport.DiscoverIn(dir)
		switch len(candidates) {
		case 0:
			// fall through to prompt or allowMissing
		case 1:
			return candidates[0].Path, nil
		default:
			if o.nonInteractive {
				return candidates[0].Path, nil // newest
			}
			labels := make([]string, len(candidates))
			for i, c := range candidates {
				labels[i] = fmt.Sprintf("%s  (%s)", filepath.Base(c.Path), c.ModTime.Format("2006-01-02 15:04"))
			}
			idx, err := p.Choice("Multiple Violentmonkey export-zips in Downloads. Pick one:", labels, 0)
			if err != nil {
				return "", err
			}
			return candidates[idx].Path, nil
		}
	}
	if allowMissing {
		return "", nil
	}
	if o.nonInteractive {
		return "", errors.New("no export-zip found in Downloads; pass --export")
	}
	return p.Text("Path to Violentmonkey export-zip", "")
}

// pickLocalScript selects the userscript from the export-zip.
// Selection order: --script flag > single script > match against upstreamName > prompt.
func pickLocalScript(scripts []vmexport.Script, o *options, p *prompt.Prompter, upstreamName string) (*vmexport.Script, error) {
	if o.scriptName != "" {
		return vmexport.FindByName(scripts, o.scriptName)
	}
	if len(scripts) == 1 {
		return &scripts[0], nil
	}
	if upstreamName != "" {
		if s, err := vmexport.FindByName(scripts, upstreamName); err == nil {
			return s, nil
		}
	}
	if o.nonInteractive {
		names := make([]string, len(scripts))
		for i, s := range scripts {
			names[i] = s.Header.Name
		}
		return nil, fmt.Errorf("export contains %d scripts and no match; pass --script (one of: %v)", len(scripts), names)
	}
	labels := make([]string, len(scripts))
	for i, s := range scripts {
		labels[i] = fmt.Sprintf("%s  (@version %s)", s.Header.Name, s.Header.Version)
	}
	idx, err := p.Choice("Which userscript do you want to rebase?", labels, -1)
	if err != nil {
		return nil, err
	}
	return &scripts[idx], nil
}

// resolveRepo decides which GitHub repo hosts the upstream userscript.
// Precedence: --repo flag > extracted from local script header > prompt.
func resolveRepo(o *options, local *vmexport.Script, p *prompt.Prompter) (string, error) {
	if o.repo != "" {
		return o.repo, nil
	}
	if extracted := local.Header.ExtractGitHubRepo(); extracted != "" {
		return extracted, nil
	}
	if o.nonInteractive {
		return "", fmt.Errorf("could not auto-detect upstream repo for script %q; pass --repo", local.Header.Name)
	}
	hint := "https://github.com/owner/repo"
	return p.Text("GitHub repo hosting the upstream userscript", hint)
}

// resolveTargetRelease decides which upstream release to target.
// Precedence: --release flag > latest stable > prompt from listing.
func resolveTargetRelease(o *options, p *prompt.Prompter, gh *github.Client, repo github.Repo) (string, error) {
	if o.release != "" {
		return o.release, nil
	}
	if tag, err := gh.LatestStableTag(repo); err == nil && tag != "" {
		return tag, nil
	}
	releases, err := gh.ListReleases(repo)
	if err != nil {
		return "", fmt.Errorf("list releases: %w", err)
	}
	if len(releases) == 0 {
		if o.nonInteractive {
			return "", fmt.Errorf("repo %s has no releases or tags; pass --release with a branch or commit-ish", repo)
		}
		return p.Text("No releases or tags found; enter a branch or commit-ish to use", "main")
	}
	if o.nonInteractive {
		return releases[0].Tag, nil
	}
	labels := make([]string, 0, len(releases))
	for _, r := range releases {
		label := r.Tag
		if r.Prerelease {
			label += "  (prerelease)"
		}
		labels = append(labels, label)
	}
	idx, err := p.Choice(fmt.Sprintf("Pick a target release for %s:", repo), labels, 0)
	if err != nil {
		return "", err
	}
	return releases[idx].Tag, nil
}

// resolveUpstreamPath decides which file in the repo tree is the upstream
// userscript.
// Precedence: --upstream-path flag > unique *.user.js in tree > match by @name
// against installed > prompt.
func resolveUpstreamPath(o *options, p *prompt.Prompter, gh *github.Client, repo github.Repo, ref, installedName string) (string, error) {
	if o.upstreamPath != "" {
		return o.upstreamPath, nil
	}
	paths, err := gh.FindUserScripts(repo, ref)
	if err != nil {
		return "", fmt.Errorf("list upstream userscripts: %w", err)
	}
	switch len(paths) {
	case 0:
		if o.nonInteractive {
			return "", fmt.Errorf("no .user.js found in %s@%s; pass --upstream-path", repo, ref)
		}
		return p.Text(fmt.Sprintf("No .user.js found in %s@%s; enter the upstream path manually", repo, ref), "")
	case 1:
		return paths[0], nil
	}
	// Multiple candidates: fetch each to check @name.
	var nameMatches []string
	for _, path := range paths {
		body, err := gh.FetchRaw(repo, ref, path)
		if err != nil {
			continue
		}
		h, err := userscript.Parse(body)
		if err != nil {
			continue
		}
		if h.Name == installedName {
			nameMatches = append(nameMatches, path)
		}
	}
	if len(nameMatches) == 1 {
		return nameMatches[0], nil
	}
	// More than one matches by @name. Prefer the path whose basename is the
	// "canonical" form: the script's @name written as a filename, with no
	// extra modifier suffix (beta, alpha, dev, rc, noupdate, test).
	if len(nameMatches) > 1 {
		if canonical := pickCanonicalUpstreamPath(nameMatches, installedName); canonical != "" {
			return canonical, nil
		}
	}
	if o.nonInteractive {
		return "", fmt.Errorf("multiple .user.js files in %s@%s, %d matched installed @name %q; pass --upstream-path (candidates: %v)",
			repo, ref, len(nameMatches), installedName, paths)
	}
	idx, err := p.Choice(fmt.Sprintf("Pick the upstream .user.js path in %s@%s:", repo, ref), paths, 0)
	if err != nil {
		return "", err
	}
	return paths[idx], nil
}

// modifierSuffixes are common filename markers for non-canonical build variants
// (debug/beta/etc.). We deprioritise paths whose basename contains them.
var modifierSuffixes = []string{
	"-beta", "-alpha", "-rc", "-dev", "-test", "-debug", "-canary",
	"-noupdate", "-nightly",
}

// pickCanonicalUpstreamPath returns the most "canonical" path from a slice of
// candidates that all match the installed @name. Heuristics, in order:
//  1. basename exactly equals `<sanitized-installed-name>.user.js`.
//  2. basename contains none of the modifier markers (beta, alpha, etc.).
//  3. shortest basename.
//
// Returns "" if no preference can be derived.
func pickCanonicalUpstreamPath(paths []string, installedName string) string {
	if len(paths) == 0 {
		return ""
	}
	wantBase := filenameFromName(installedName)
	var unmodified []string
	for _, p := range paths {
		base := filepath.Base(p)
		if base == wantBase {
			return p
		}
		hasModifier := false
		baseLower := strings.ToLower(base)
		for _, suf := range modifierSuffixes {
			if strings.Contains(baseLower, suf) {
				hasModifier = true
				break
			}
		}
		if !hasModifier {
			unmodified = append(unmodified, p)
		}
	}
	if len(unmodified) == 1 {
		return unmodified[0]
	}
	if len(unmodified) > 1 {
		return shortestBase(unmodified)
	}
	return shortestBase(paths)
}

func shortestBase(paths []string) string {
	best := paths[0]
	for _, p := range paths[1:] {
		if len(filepath.Base(p)) < len(filepath.Base(best)) {
			best = p
		}
	}
	return best
}

// filenameFromName converts a userscript @name into its conventional filename
// by replacing spaces with hyphens and appending `.user.js`.
func filenameFromName(name string) string {
	out := make([]rune, 0, len(name))
	for _, r := range name {
		if r == ' ' {
			out = append(out, '-')
			continue
		}
		out = append(out, r)
	}
	return string(out) + ".user.js"
}

// stdinPrompter returns a prompt.Prompter wired to real stdin/stderr.
func stdinPrompter() *prompt.Prompter {
	return prompt.New(os.Stdin, os.Stderr)
}
