package merge

import (
	"os/exec"
	"strings"
	"testing"
)

func skipIfNoDiff(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("diff"); err != nil {
		t.Skip("`diff` not on PATH; skipping")
	}
}

func TestComputeDiff_IdenticalFiles(t *testing.T) {
	skipIfNoDiff(t)
	a := []byte("alpha\nbeta\n")
	patch, err := ComputeDiff(a, a)
	if err != nil {
		t.Fatalf("ComputeDiff: %v", err)
	}
	if patch != "" {
		t.Errorf("identical files should produce empty patch; got %q", patch)
	}
}

func TestComputeDiff_DiffersProducesParsablePatch(t *testing.T) {
	skipIfNoDiff(t)
	a := []byte("alpha\nbeta\ngamma\n")
	b := []byte("alpha\nBETA\ngamma\n")
	patch, err := ComputeDiff(a, b)
	if err != nil {
		t.Fatalf("ComputeDiff: %v", err)
	}
	if !strings.Contains(patch, "@@") {
		t.Errorf("expected unified-diff hunk marker; got %q", patch)
	}
	hunks, err := ParseUnifiedDiff(patch)
	if err != nil {
		t.Fatalf("ParseUnifiedDiff round-trip: %v", err)
	}
	if len(hunks) != 1 {
		t.Errorf("got %d hunks, want 1", len(hunks))
	}
}

func TestComputeDiff_RoundTripSpliceIdentity(t *testing.T) {
	skipIfNoDiff(t)
	a := []byte("alpha\nbeta\ngamma\ndelta\nepsilon\n")
	b := []byte("alpha\nBETA\ngamma\nDELTA\nepsilon\n")
	patch, err := ComputeDiff(a, b)
	if err != nil {
		t.Fatalf("ComputeDiff: %v", err)
	}
	hunks, err := ParseUnifiedDiff(patch)
	if err != nil {
		t.Fatalf("ParseUnifiedDiff: %v", err)
	}
	got, err := Splice(a, hunks)
	if err != nil {
		t.Fatalf("Splice: %v", err)
	}
	if string(got) != string(b) {
		t.Errorf("round-trip identity broken:\ngot  %q\nwant %q", string(got), string(b))
	}
}
