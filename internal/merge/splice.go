package merge

import (
	"fmt"
	"strings"
)

// ConflictError indicates a hunk's pre-image context could not be located in the target.
type ConflictError struct {
	HunkIndex int
	Hunk      Hunk
}

func (e *ConflictError) Error() string {
	return fmt.Sprintf("hunk %d at old line %d: pre-image not found in target",
		e.HunkIndex, e.Hunk.OldStart)
}

// CarryPolicy controls which hunks survive into the final splice.
type CarryPolicy int

const (
	CarryWhitespaceOnly CarryPolicy = iota // drop whitespace-only, keep substantive
	CarryAll                               // keep everything
	CarryNone                              // drop everything
)

// Filter applies the carry policy to a slice of hunks, returning the hunks to splice.
func Filter(hunks []Hunk, policy CarryPolicy) []Hunk {
	switch policy {
	case CarryAll:
		return hunks
	case CarryNone:
		return nil
	}
	out := make([]Hunk, 0, len(hunks))
	for _, h := range hunks {
		if h.Classify() != HunkWhitespaceOnly {
			out = append(out, h)
		}
	}
	return out
}

// Splice applies the given hunks to target by exact-context match.
// Each hunk's pre-image (context + removed lines) must appear verbatim as a
// contiguous run in target; the run is replaced with the hunk's post-image
// (context + added lines). Hunks are applied in order. If any hunk's pre-image
// cannot be located, ConflictError is returned and target is not modified.
func Splice(target []byte, hunks []Hunk) ([]byte, error) {
	lines, trailingNewline := splitLines(target)
	for i, h := range hunks {
		pre := h.PreImageLines()
		if len(pre) == 0 {
			return nil, fmt.Errorf("hunk %d: empty pre-image (pure insertion hunks not supported)", i)
		}
		idx := findSubsequence(lines, pre)
		if idx < 0 {
			return nil, &ConflictError{HunkIndex: i, Hunk: h}
		}
		post := h.PostImageLines()
		next := make([]string, 0, len(lines)-len(pre)+len(post))
		next = append(next, lines[:idx]...)
		next = append(next, post...)
		next = append(next, lines[idx+len(pre):]...)
		lines = next
	}
	return joinLines(lines, trailingNewline), nil
}

// splitLines splits b on '\n' and reports whether b ended in a newline.
// The trailing empty element produced by a terminal newline is stripped.
func splitLines(b []byte) ([]string, bool) {
	s := string(b)
	trailing := strings.HasSuffix(s, "\n")
	if trailing {
		s = s[:len(s)-1]
	}
	if s == "" {
		return nil, trailing
	}
	return strings.Split(s, "\n"), trailing
}

func joinLines(lines []string, trailingNewline bool) []byte {
	s := strings.Join(lines, "\n")
	if trailingNewline {
		s += "\n"
	}
	return []byte(s)
}

func findSubsequence(haystack, needle []string) int {
	if len(needle) == 0 || len(needle) > len(haystack) {
		return -1
	}
outer:
	for i := 0; i+len(needle) <= len(haystack); i++ {
		for j := range needle {
			if haystack[i+j] != needle[j] {
				continue outer
			}
		}
		return i
	}
	return -1
}
