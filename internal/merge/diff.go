package merge

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
)

// ErrDiffMissing indicates the `diff` utility could not be located on PATH.
var ErrDiffMissing = errors.New("merge: `diff` utility not found on PATH")

// ComputeDiff returns the unified-diff text comparing a (the merge base) to
// b (the locally-modified version). The implementation shells out to the
// POSIX `diff -u` utility, which is present by default on Linux and macOS.
//
// The returned patch is suitable for ParseUnifiedDiff.
//
// `diff` exits with code 1 when files differ; this is not treated as an
// error. Exit codes >= 2 (true failures) are surfaced.
func ComputeDiff(a, b []byte) (string, error) {
	if _, err := exec.LookPath("diff"); err != nil {
		return "", ErrDiffMissing
	}

	tmpA, err := writeTemp(a, "merge-base-*.txt")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmpA)
	tmpB, err := writeTemp(b, "merge-local-*.txt")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmpB)

	cmd := exec.Command("diff", "-u", tmpA, tmpB)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err = cmd.Run()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			// diff(1): exit 0 = identical, 1 = different, >=2 = trouble.
			if exitErr.ExitCode() == 1 {
				return stdout.String(), nil
			}
		}
		return "", fmt.Errorf("merge: diff failed: %w (stderr: %s)", err, stderr.String())
	}
	// Exit 0: identical files; empty diff.
	return "", nil
}

func writeTemp(content []byte, pattern string) (string, error) {
	f, err := os.CreateTemp("", pattern)
	if err != nil {
		return "", fmt.Errorf("merge: create temp: %w", err)
	}
	if _, err := f.Write(content); err != nil {
		f.Close()
		os.Remove(f.Name())
		return "", fmt.Errorf("merge: write temp: %w", err)
	}
	if err := f.Close(); err != nil {
		os.Remove(f.Name())
		return "", fmt.Errorf("merge: close temp: %w", err)
	}
	return f.Name(), nil
}
