package vmexport

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDiscoverIn_OrdersByMtimeDesc(t *testing.T) {
	dir := t.TempDir()
	older := filepath.Join(dir, "Violentmonkey_2026-01-01.zip")
	newer := filepath.Join(dir, "Violentmonkey_2026-05-27.zip")
	other := filepath.Join(dir, "not-a-vm-export.zip")
	for _, p := range []string{older, newer, other} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatalf("write %s: %v", p, err)
		}
	}
	// Force mtimes for determinism.
	old := time.Now().Add(-48 * time.Hour)
	now := time.Now()
	_ = os.Chtimes(older, old, old)
	_ = os.Chtimes(newer, now, now)

	candidates, err := DiscoverIn(dir)
	if err != nil {
		t.Fatalf("DiscoverIn: %v", err)
	}
	if len(candidates) != 2 {
		t.Fatalf("got %d candidates, want 2", len(candidates))
	}
	if candidates[0].Path != newer {
		t.Errorf("newest first: got %q, want %q", candidates[0].Path, newer)
	}
}

func TestDiscoverIn_EmptyDir(t *testing.T) {
	dir := t.TempDir()
	candidates, err := DiscoverIn(dir)
	if err != nil {
		t.Fatalf("DiscoverIn: %v", err)
	}
	if len(candidates) != 0 {
		t.Errorf("expected zero, got %d", len(candidates))
	}
}
