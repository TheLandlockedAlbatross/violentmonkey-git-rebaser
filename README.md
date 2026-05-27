# violentmonkey-git-rebaser

A command-line tool that installs or updates Violentmonkey userscripts from a
GitHub repository. When the script is already installed locally, the tool
rebases your local modifications onto the new upstream release rather than
overwriting them.

## Two modes

The tool selects one of two modes automatically based on whether the target
userscript is present in your Violentmonkey export-zip:

- **Update**: the script is installed; the tool fetches the upstream pristine
  at your installed `@version` (the merge base), fetches the upstream pristine
  at the target release (the merge head), extracts the diff between the merge
  base and your locally-modified copy, applies the surviving hunks to the
  merge head, and writes the resulting userscript.
- **Bootstrap**: the script is not installed; the tool fetches the upstream
  userscript at the target release and writes it as-is. No merge, no version
  tagging.

Either way, the tool writes the userscript to a temp file under `--tmp` and
opens it in Firefox. Violentmonkey shows its normal install or reinstall
prompt. Because `@namespace` and `@name` are preserved on update, the
reinstall keeps the script's `GM_setValue` state.

The tool does not write to the Firefox profile.

## Inputs

All inputs are optional. The tool auto-discovers anything it can, and prompts
on stdin when a choice is ambiguous.

| Flag              | Auto-detection source                                                         |
|-------------------|-------------------------------------------------------------------------------|
| `--profile`       | the default profile in `profiles.ini` (handles `[Install*]` and legacy flags) |
| `--export`        | newest `[Vv]iolentmonkey_*.zip` under `~/Downloads`                           |
| `--repo`          | first `github.com` URL found in the script's `@homepageURL`, `@source`, `@supportURL`, `@updateURL`, `@downloadURL`, `@namespace`, `@icon`, `@license`, or any other header field |
| `--upstream-path` | the unique `.user.js` in the repo tree at the target ref, or the one whose `@name` matches the installed script (with a heuristic preference for the canonical filename over `-beta`, `-alpha`, `-noupdate`, etc.) |
| `--release`       | the newest version-tagged tag from the Releases API or Tags API (filters out moving refs like `stable`, `beta`, `main`) |
| `--script`        | the only script in the zip, or the one whose `@name` matches upstream         |

Pass `--non-interactive` to fail instead of prompting when input is needed.
Pass `--no-open` to skip opening the result in Firefox.

## Installation

When releases exist:

```
curl -L https://github.com/TheLandlockedAlbatross/violentmonkey-git-rebaser/releases/latest/download/violentmonkey-git-rebaser-linux-amd64 -o ~/.local/bin/violentmonkey-git-rebaser
chmod +x ~/.local/bin/violentmonkey-git-rebaser
```

With Go installed:

```
go install github.com/TheLandlockedAlbatross/violentmonkey-git-rebaser/cmd/violentmonkey-git-rebaser@latest
```

Runtime dependencies: Firefox with Violentmonkey installed. The POSIX `diff`
utility is required for the merge mode (preinstalled on Linux and macOS;
needs separate provisioning on Windows).

## Usage

The typical invocation is the bare binary name:

```
violentmonkey-git-rebaser
```

The tool auto-detects everything possible, prompts only if it must, and opens
the result in Firefox. Run `violentmonkey-git-rebaser --help` for the full
flag set.

Bootstrap a script that is not yet installed:

```
violentmonkey-git-rebaser --repo https://github.com/owner/userscript-repo
```

Skip every auto-detection step:

```
violentmonkey-git-rebaser \
  --profile       ~/.mozilla/firefox/wjx0uxui.default-release \
  --tmp           /tmp \
  --export        ~/Downloads/violentmonkey_2026-05-27.zip \
  --repo          https://github.com/owner/userscript-repo \
  --upstream-path builds/script.user.js \
  --release       1.2.3
```

## Splice behaviour

Each hunk from the local-mods patch is applied to the merge head by
exact-context match. There is no fuzzy matching. If a hunk's pre-image
context is not found verbatim in the merge head, the hunk is reported as a
conflict and the run exits non-zero. The original patch is written to the
working directory for manual inspection.

By default, whitespace-only hunks (typically the result of an editor's
trim-on-save behaviour) are dropped before splicing. The `--version-tag` flag
controls a suffix appended to the merged script's `@version`. The suffix is
applied only when local modifications are actually carried forward. A
bootstrap install or a clean update (no local mods) leaves `@version` as-is,
so Violentmonkey's auto-updater continues to track upstream.

## Release discovery

Given only a `--repo`, the tool tries, in this order:

1. The GitHub Releases API. Pre-releases are skipped.
2. The GitHub Tags API.

Tags whose names do not look like a version (no leading `v?\d+\.\d+`) are
skipped, so deployment branches such as `stable`, `beta`, `main`, and `master`
do not get picked as a release target. The first remaining entry wins.

If no version-tagged release is found, the tool errors with a message
suggesting an explicit `--release <tag>` or `--release <branch>`. Roadmap
work (see below) will add a `--custom-build` flag for locally-built
userscripts that cannot be fetched from a tagged release.

## Testing

```
go test ./...                       # full suite
go test ./... -v                    # verbose
go test -race ./...                 # with the race detector
go test -cover ./internal/merge     # coverage for one package
```

Several tests shell out to the POSIX `diff` utility and self-skip when
`diff` is not on `PATH`. The end-to-end integration tests under
`cmd/violentmonkey-git-rebaser/` use `httptest.Server` to mock GitHub and
build the input zip in-memory, so they run hermetically.

## Roadmap

Done:

- merge engine: unified-diff parse, whitespace classifier, exact-context splice
- update mode and bootstrap mode
- auto-discovery for profile, export-zip, repo, upstream-path, target release
- interactive prompts for ambiguous cases

Pending:

- config persistence: sticky TOML under `~/.config/violentmonkey-git-rebaser/`
  so subsequent runs need zero input.
- `--custom-build` for userscripts that can only be obtained as a local file.
- Interactive per-hunk carry mode (review every hunk yes/no/edit before
  splicing).
- `--gui` mode: HTML picker served on localhost, rendered in Firefox.
- Cross-platform release pipeline (linux/macOS/windows, x86_64/arm64) and an
  AUR package.

## License

MIT. See LICENSE.
