package merge

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestParseUnifiedDiff(t *testing.T) {
	patch := `--- a/foo
+++ b/foo
@@ -1,3 +1,3 @@
 alpha
-beta
+BETA
 gamma
@@ -10,2 +10,3 @@
 delta
+epsilon
 zeta
`
	hunks, err := ParseUnifiedDiff(patch)
	if err != nil {
		t.Fatalf("ParseUnifiedDiff: %v", err)
	}
	if len(hunks) != 2 {
		t.Fatalf("got %d hunks, want 2", len(hunks))
	}
	h1 := hunks[0]
	if h1.OldStart != 1 || h1.OldCount != 3 || h1.NewStart != 1 || h1.NewCount != 3 {
		t.Errorf("hunk 1 header: got -%d,%d +%d,%d", h1.OldStart, h1.OldCount, h1.NewStart, h1.NewCount)
	}
	wantH1Lines := []HunkLine{
		{' ', "alpha"}, {'-', "beta"}, {'+', "BETA"}, {' ', "gamma"},
	}
	if !equalHunkLines(h1.Lines, wantH1Lines) {
		t.Errorf("hunk 1 lines: got %v, want %v", h1.Lines, wantH1Lines)
	}
	h2 := hunks[1]
	if h2.OldStart != 10 || h2.NewStart != 10 || h2.OldCount != 2 || h2.NewCount != 3 {
		t.Errorf("hunk 2 header: got -%d,%d +%d,%d", h2.OldStart, h2.OldCount, h2.NewStart, h2.NewCount)
	}
}

func TestParseUnifiedDiff_NoHunks(t *testing.T) {
	_, err := ParseUnifiedDiff("--- a\n+++ b\n")
	if err == nil {
		t.Fatal("expected error for patch with no hunks")
	}
}

func TestClassify(t *testing.T) {
	cases := []struct {
		name string
		h    Hunk
		want HunkKind
	}{
		{
			name: "trailing whitespace removed",
			h: Hunk{Lines: []HunkLine{
				{' ', "context"},
				{'-', "  text  "},
				{'+', "  text"},
				{' ', "context"},
			}},
			want: HunkWhitespaceOnly,
		},
		{
			name: "indent changed",
			h: Hunk{Lines: []HunkLine{
				{'-', "  body"},
				{'+', "    body"},
			}},
			want: HunkWhitespaceOnly,
		},
		{
			name: "substantive change",
			h: Hunk{Lines: []HunkLine{
				{'-', "return false;"},
				{'+', "return true;"},
			}},
			want: HunkSubstantive,
		},
		{
			name: "asymmetric add",
			h: Hunk{Lines: []HunkLine{
				{'-', "one"},
				{'+', "one"},
				{'+', "extra"},
			}},
			want: HunkSubstantive,
		},
		{
			name: "pure insertion",
			h: Hunk{Lines: []HunkLine{
				{' ', "context"},
				{'+', "new line"},
				{' ', "context"},
			}},
			want: HunkSubstantive,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.h.Classify(); got != tc.want {
				t.Errorf("Classify: got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestFilter(t *testing.T) {
	ws := Hunk{Lines: []HunkLine{{'-', "x "}, {'+', "x"}}}
	sub := Hunk{Lines: []HunkLine{{'-', "a"}, {'+', "b"}}}
	hunks := []Hunk{ws, sub}

	if got := Filter(hunks, CarryAll); len(got) != 2 {
		t.Errorf("CarryAll: got %d, want 2", len(got))
	}
	if got := Filter(hunks, CarryNone); len(got) != 0 {
		t.Errorf("CarryNone: got %d, want 0", len(got))
	}
	got := Filter(hunks, CarryWhitespaceOnly)
	if len(got) != 1 {
		t.Fatalf("CarryWhitespaceOnly: got %d, want 1", len(got))
	}
	if got[0].Lines[0].Text != "a" {
		t.Errorf("CarryWhitespaceOnly kept the wrong hunk: %v", got[0])
	}
}

func TestSplice_ExactContextMatch(t *testing.T) {
	target := []byte("alpha\nbeta\ngamma\ndelta\n")
	h := Hunk{Lines: []HunkLine{
		{' ', "alpha"},
		{'-', "beta"},
		{'+', "BETA"},
		{' ', "gamma"},
	}}
	got, err := Splice(target, []Hunk{h})
	if err != nil {
		t.Fatalf("Splice: %v", err)
	}
	want := "alpha\nBETA\ngamma\ndelta\n"
	if string(got) != want {
		t.Errorf("Splice output:\ngot  %q\nwant %q", string(got), want)
	}
}

func TestSplice_ContextShiftedInTarget(t *testing.T) {
	// Pre-image exists in target but offset from the hunk's original line numbers.
	// Splice should locate by content match, not by line number.
	target := []byte("prefix1\nprefix2\nalpha\nbeta\ngamma\nsuffix\n")
	h := Hunk{
		OldStart: 1, NewStart: 1, // wrong line numbers, intentional
		Lines: []HunkLine{
			{' ', "alpha"},
			{'-', "beta"},
			{'+', "BETA"},
			{' ', "gamma"},
		},
	}
	got, err := Splice(target, []Hunk{h})
	if err != nil {
		t.Fatalf("Splice: %v", err)
	}
	want := "prefix1\nprefix2\nalpha\nBETA\ngamma\nsuffix\n"
	if string(got) != want {
		t.Errorf("Splice output:\ngot  %q\nwant %q", string(got), want)
	}
}

func TestSplice_ConflictWhenPreImageAbsent(t *testing.T) {
	target := []byte("alpha\ndifferent\ngamma\n")
	h := Hunk{Lines: []HunkLine{
		{' ', "alpha"},
		{'-', "beta"},
		{'+', "BETA"},
		{' ', "gamma"},
	}}
	_, err := Splice(target, []Hunk{h})
	if err == nil {
		t.Fatal("expected ConflictError, got nil")
	}
	var ce *ConflictError
	if !errors.As(err, &ce) {
		t.Errorf("expected ConflictError, got %T: %v", err, err)
	}
}

func TestTagVersion(t *testing.T) {
	in := []byte("// ==UserScript==\n// @version      1.0.0\n// @other\n// ==/UserScript==\n")
	got, err := TagVersion(in, "+local")
	if err != nil {
		t.Fatalf("TagVersion: %v", err)
	}
	want := "// ==UserScript==\n// @version      1.0.0+local\n// @other\n// ==/UserScript==\n"
	if string(got) != want {
		t.Errorf("TagVersion:\ngot  %q\nwant %q", string(got), want)
	}
}

func TestTagVersion_EmptySuffixIsNoOp(t *testing.T) {
	in := []byte("// @version 1.0.0\n")
	got, err := TagVersion(in, "")
	if err != nil {
		t.Fatalf("TagVersion: %v", err)
	}
	if string(got) != string(in) {
		t.Errorf("empty suffix should be no-op; got %q", string(got))
	}
}

func TestTagVersion_OnlyFirstOccurrenceTagged(t *testing.T) {
	in := []byte("// @version 1.0.0\n// @version 2.0.0\n")
	got, err := TagVersion(in, "+x")
	if err != nil {
		t.Fatalf("TagVersion: %v", err)
	}
	want := "// @version 1.0.0+x\n// @version 2.0.0\n"
	if string(got) != want {
		t.Errorf("got %q, want %q", string(got), want)
	}
}

func TestReadVersion(t *testing.T) {
	in := []byte("// @version      1.14.24.1+local\n")
	v, err := ReadVersion(in)
	if err != nil {
		t.Fatalf("ReadVersion: %v", err)
	}
	if v != "1.14.24.1+local" {
		t.Errorf("got %q, want 1.14.24.1+local", v)
	}
}

func TestEndToEnd_FixturePipeline(t *testing.T) {
	if _, err := exec.LookPath("diff"); err != nil {
		t.Skip("`diff` not in PATH; skipping fixture pipeline test")
	}
	dir := "testdata"
	oldPath := filepath.Join(dir, "script-old.user.js")
	localPath := filepath.Join(dir, "script-local.user.js")
	newPath := filepath.Join(dir, "script-new.user.js")
	mergedPath := filepath.Join(dir, "script-merged.user.js")

	newPristine := mustRead(t, newPath)
	expected := mustRead(t, mergedPath)

	// 1. Produce the local-mods patch by shelling out to diff -u.
	cmd := exec.Command("diff", "-u", oldPath, localPath)
	out, _ := cmd.Output() // diff exits 1 when files differ; that's fine
	if len(out) == 0 {
		t.Fatal("diff produced empty output; fixtures are identical")
	}

	// 2. Parse, classify, filter (whitespace-only policy is default).
	hunks, err := ParseUnifiedDiff(string(out))
	if err != nil {
		t.Fatalf("ParseUnifiedDiff: %v", err)
	}
	hunks = Filter(hunks, CarryWhitespaceOnly)
	if len(hunks) == 0 {
		t.Fatal("Filter dropped all hunks; expected at least one substantive hunk")
	}

	// 3. Splice surviving hunks onto new-pristine.
	merged, err := Splice(newPristine, hunks)
	if err != nil {
		t.Fatalf("Splice: %v", err)
	}

	// 4. Tag the version line.
	merged, err = TagVersion(merged, "+local")
	if err != nil {
		t.Fatalf("TagVersion: %v", err)
	}

	// 5. Compare to expected output.
	if string(merged) != string(expected) {
		t.Errorf("pipeline output does not match expected fixture\n--- got ---\n%s\n--- want ---\n%s",
			string(merged), string(expected))
	}
}

// equalHunkLines is a small helper since []HunkLine doesn't have reflect-friendly behaviour in tests.
func equalHunkLines(a, b []HunkLine) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return b
}
