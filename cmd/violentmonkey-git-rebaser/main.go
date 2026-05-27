package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/TheLandlockedAlbatross/violentmonkey-git-rebaser/internal/github"
	"github.com/TheLandlockedAlbatross/violentmonkey-git-rebaser/internal/merge"
	"github.com/TheLandlockedAlbatross/violentmonkey-git-rebaser/internal/profile"
	"github.com/TheLandlockedAlbatross/violentmonkey-git-rebaser/internal/prompt"
	"github.com/TheLandlockedAlbatross/violentmonkey-git-rebaser/internal/userscript"
	"github.com/TheLandlockedAlbatross/violentmonkey-git-rebaser/internal/vmexport"
)

type options struct {
	profile        string
	tmp            string
	exportPath     string
	repo           string
	upstreamPath   string
	release        string
	scriptName     string
	versionTag     string
	noOpen         bool
	keep           bool
	verbose        bool
	nonInteractive bool
}

func parseFlags(args []string) (*options, error) {
	fs := flag.NewFlagSet("violentmonkey-git-rebaser", flag.ContinueOnError)
	o := &options{}
	fs.StringVar(&o.profile, "profile", "", "Firefox profile dir (auto-detected from profiles.ini if omitted)")
	fs.StringVar(&o.tmp, "tmp", os.TempDir(), "parent directory for the working directory")
	fs.StringVar(&o.exportPath, "export", "", "path to Violentmonkey export-zip (auto-detected from ~/Downloads if omitted)")
	fs.StringVar(&o.repo, "repo", "", "GitHub repo hosting the upstream userscript (auto-detected from script header if omitted)")
	fs.StringVar(&o.upstreamPath, "upstream-path", "", "path within the repo to the .user.js file (auto-detected from repo tree if omitted)")
	fs.StringVar(&o.release, "release", "", "target release tag, branch, or commit-ish (defaults to latest stable release)")
	fs.StringVar(&o.scriptName, "script", "", "userscript @name to update (auto-detected when zip has one script or matches upstream)")
	fs.StringVar(&o.versionTag, "version-tag", "+local", "suffix appended to the merged script's @version when there are local mods (\"\" to disable)")
	fs.BoolVar(&o.noOpen, "no-open", false, "do not open the merged userscript in Firefox at the end")
	fs.BoolVar(&o.keep, "keep", false, "keep the working directory after the run")
	fs.BoolVar(&o.verbose, "v", false, "verbose progress output")
	fs.BoolVar(&o.nonInteractive, "non-interactive", false, "fail instead of prompting when input is needed")

	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	return o, nil
}

func main() {
	o, err := parseFlags(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(2)
	}
	if err := run(o, github.NewClient(), stdinPrompter()); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(o *options, gh *github.Client, p *prompt.Prompter) error {
	// 1. Resolve and validate the Firefox profile.
	profilePath, err := resolveProfile(o, p)
	if err != nil {
		return err
	}
	prof, err := profile.Validate(profilePath)
	if err != nil {
		return err
	}
	logf(o, "profile: %s (Violentmonkey %s)", prof.Path, prof.VMVersion)
	if !prof.VMActive {
		fmt.Fprintln(os.Stderr, "warning: Violentmonkey is installed but not active in this profile")
	}

	// 2. Resolve the VM export-zip. When --repo is set explicitly, a missing
	// export is fine (we'll proceed in bootstrap mode).
	allowMissingExport := o.repo != ""
	exportPath, err := resolveExport(o, p, allowMissingExport)
	if err != nil {
		return err
	}
	var scripts []vmexport.Script
	if exportPath != "" {
		logf(o, "export: %s", exportPath)
		scripts, err = vmexport.Open(exportPath)
		if err != nil {
			return err
		}
		logf(o, "export contains %d userscripts", len(scripts))
	} else {
		logf(o, "no export-zip provided; will install fresh from --repo")
	}

	// 3. If we have no zip and no --repo, we can't proceed.
	if exportPath == "" && o.repo == "" {
		return errors.New("nothing to do: pass --export to update an installed script, or --repo to install a new one")
	}

	// 4. Pick (provisionally) the local script. If --script is set or there's
	// exactly one script in the zip, we can lock it in now. Otherwise we'll
	// match by upstream @name after fetching new-pristine, or accept None
	// (→ bootstrap mode) if the zip simply doesn't contain it.
	var local *vmexport.Script
	if o.scriptName != "" {
		local, err = vmexport.FindByName(scripts, o.scriptName)
		if err != nil {
			return err
		}
	} else if len(scripts) == 1 && o.repo == "" {
		// Single-script zip with no repo hint: the one script must be it.
		local = &scripts[0]
	}

	// 5. Decide repo.
	if local == nil && o.repo == "" && len(scripts) > 1 {
		// No script locked yet and no repo flag: prompt to pick a script up
		// front so we can read its header for the repo.
		local, err = pickLocalScript(scripts, o, p, "")
		if err != nil {
			return err
		}
	}
	repoStr, err := resolveRepo(o, local, p)
	if err != nil {
		return err
	}
	repo, err := github.ParseRepo(repoStr)
	if err != nil {
		return err
	}
	logf(o, "repo: %s", repo)

	workdir, err := os.MkdirTemp(o.tmp, "vmgr-*")
	if err != nil {
		return fmt.Errorf("create workdir: %w", err)
	}
	defer func() {
		if !o.keep {
			_ = os.RemoveAll(workdir)
		}
	}()
	logf(o, "workdir: %s", workdir)

	// 6. Resolve target release.
	newVer, err := resolveTargetRelease(o, p, gh, repo)
	if err != nil {
		return err
	}
	logf(o, "target release: %s", newVer)

	// 7. Resolve upstream-path.
	installedName := ""
	if local != nil {
		installedName = local.Header.Name
	}
	upstreamPath, err := resolveUpstreamPath(o, p, gh, repo, newVer, installedName)
	if err != nil {
		return err
	}
	logf(o, "upstream-path: %s", upstreamPath)

	// 8. Fetch new-pristine.
	logf(o, "fetching pristine %s ...", newVer)
	newPristine, err := gh.FetchRaw(repo, newVer, upstreamPath)
	if err != nil {
		return fmt.Errorf("fetch new pristine: %w", err)
	}
	if err := os.WriteFile(filepath.Join(workdir, "new-pristine.user.js"), newPristine, 0o644); err != nil {
		return err
	}
	upstreamHeader, err := userscript.Parse(newPristine)
	if err != nil {
		return fmt.Errorf("parse upstream header: %w", err)
	}
	logf(o, "upstream script: %q @version %s", upstreamHeader.Name, upstreamHeader.Version)

	// 9. Try to match a local script to the upstream by @name.
	if local == nil && len(scripts) > 0 {
		if s, err := vmexport.FindByName(scripts, upstreamHeader.Name); err == nil {
			local = s
		}
	}

	// Two paths from here: bootstrap (local==nil) or merge (local!=nil).
	if local == nil {
		// --- Bootstrap mode: install upstream as-is ---
		fmt.Fprintf(os.Stderr,
			"%q is not in the Violentmonkey export; installing pristine %s as a fresh install\n",
			upstreamHeader.Name, newVer)
		return writeAndOpen(o, workdir, newPristine, upstreamHeader.Name, newVer)
	}

	// --- Merge mode: rebase local mods onto new-pristine ---
	logf(o, "installed script: %q @version %s @namespace %s",
		local.Header.Name, local.Header.Version, local.Header.Namespace)
	if local.Header.Version == "" {
		return errors.New("installed script has no @version line")
	}
	if upstreamHeader.Name != "" && upstreamHeader.Name != local.Header.Name {
		fmt.Fprintf(os.Stderr,
			"warning: upstream @name %q differs from installed @name %q; proceeding\n",
			upstreamHeader.Name, local.Header.Name)
	}

	oldVer := local.Header.Version
	if oldVer == newVer {
		fmt.Fprintf(os.Stderr, "already current: installed %s == target %s\n", oldVer, newVer)
		return nil
	}

	logf(o, "fetching pristine %s ...", oldVer)
	oldPristine, err := gh.FetchRaw(repo, oldVer, upstreamPath)
	if err != nil {
		return fmt.Errorf("fetch old pristine %s: %w (use --release explicitly if this version is not tagged upstream)", oldVer, err)
	}
	if err := os.WriteFile(filepath.Join(workdir, "old-pristine.user.js"), oldPristine, 0o644); err != nil {
		return err
	}

	patch, err := merge.ComputeDiff(oldPristine, local.Content)
	if err != nil {
		return fmt.Errorf("compute local-mods diff: %w", err)
	}
	if patch != "" {
		_ = os.WriteFile(filepath.Join(workdir, "local-mods.patch"), []byte(patch), 0o644)
	}
	var hunks []merge.Hunk
	if patch != "" {
		hunks, err = merge.ParseUnifiedDiff(patch)
		if err != nil {
			return fmt.Errorf("parse local-mods diff: %w", err)
		}
		logf(o, "%d hunks before filter", len(hunks))
		hunks = merge.Filter(hunks, merge.CarryWhitespaceOnly)
		logf(o, "%d hunks after whitespace-only filter", len(hunks))
	}

	merged := newPristine
	if len(hunks) > 0 {
		merged, err = merge.Splice(newPristine, hunks)
		if err != nil {
			var ce *merge.ConflictError
			if errors.As(err, &ce) {
				dumpPath := filepath.Join(workdir, "conflict.patch")
				_ = os.WriteFile(dumpPath, []byte(patch), 0o644)
				return fmt.Errorf("splice conflict on hunk %d (pre-image not found in new pristine); patch written to %s",
					ce.HunkIndex, dumpPath)
			}
			return fmt.Errorf("splice: %w", err)
		}
	}
	// Tag version only when there are actual local mods carried over.
	if len(hunks) > 0 {
		merged, err = merge.TagVersion(merged, o.versionTag)
		if err != nil {
			return fmt.Errorf("tag version: %w", err)
		}
	} else {
		logf(o, "no local modifications carried; @version left as %s", newVer)
	}

	return writeAndOpen(o, workdir, merged, local.Header.Name, newVer)
}

// writeAndOpen writes the userscript body to a stable path under o.tmp and
// (unless --no-open is set) opens it in the user's default browser, which
// triggers Violentmonkey's install or reinstall prompt.
func writeAndOpen(o *options, workdir string, body []byte, scriptName, version string) error {
	workdirPath := filepath.Join(workdir, "merged.user.js")
	if err := os.WriteFile(workdirPath, body, 0o644); err != nil {
		return err
	}
	finalPath := workdirPath
	if !o.keep {
		stablePath := filepath.Join(o.tmp, fmt.Sprintf("%s-%s.user.js", sanitize(scriptName), version))
		if err := os.WriteFile(stablePath, body, 0o644); err == nil {
			finalPath = stablePath
		}
	}
	fmt.Printf("userscript written to:\n  %s\n", finalPath)
	fmt.Printf("install in Firefox:\n  file://%s\n", finalPath)
	if !o.noOpen {
		if err := openInBrowser("file://" + finalPath); err != nil {
			fmt.Fprintf(os.Stderr, "warning: could not open browser: %v\n", err)
		}
	}
	return nil
}

func logf(o *options, format string, args ...any) {
	if o.verbose {
		fmt.Fprintf(os.Stderr, format+"\n", args...)
	}
}

func sanitize(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			out = append(out, r)
		case r == ' ':
			out = append(out, '-')
		}
	}
	if len(out) == 0 {
		return "merged"
	}
	return string(out)
}

func openInBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "linux":
		cmd = exec.Command("xdg-open", url)
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		return fmt.Errorf("unsupported GOOS: %s", runtime.GOOS)
	}
	return cmd.Start()
}
