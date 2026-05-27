package merge

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// HunkLine is one line of a unified-diff hunk body. Kind is one of ' ', '+', '-'.
type HunkLine struct {
	Kind byte
	Text string
}

// Hunk is one unified-diff hunk.
type Hunk struct {
	OldStart, OldCount int
	NewStart, NewCount int
	Lines              []HunkLine
}

// PreImageLines returns the lines as they appear in the source file (context + removed).
func (h Hunk) PreImageLines() []string {
	out := make([]string, 0, len(h.Lines))
	for _, l := range h.Lines {
		if l.Kind == ' ' || l.Kind == '-' {
			out = append(out, l.Text)
		}
	}
	return out
}

// PostImageLines returns the lines as they should appear after applying (context + added).
func (h Hunk) PostImageLines() []string {
	out := make([]string, 0, len(h.Lines))
	for _, l := range h.Lines {
		if l.Kind == ' ' || l.Kind == '+' {
			out = append(out, l.Text)
		}
	}
	return out
}

// HunkKind classifies a hunk's content.
type HunkKind int

const (
	HunkSubstantive HunkKind = iota
	HunkWhitespaceOnly
)

// Classify reports whether the hunk only differs in whitespace.
// A hunk is whitespace-only when every removed line pairs 1:1 with an added line
// that has identical text after trimming all surrounding whitespace, and there
// are no unpaired additions or removals.
func (h Hunk) Classify() HunkKind {
	var removed, added []string
	for _, l := range h.Lines {
		switch l.Kind {
		case '-':
			removed = append(removed, l.Text)
		case '+':
			added = append(added, l.Text)
		}
	}
	if len(removed) != len(added) || len(removed) == 0 {
		return HunkSubstantive
	}
	for i := range removed {
		if strings.TrimSpace(removed[i]) != strings.TrimSpace(added[i]) {
			return HunkSubstantive
		}
	}
	return HunkWhitespaceOnly
}

var hunkHeaderRe = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

// ParseUnifiedDiff parses unified-diff text (the output of `diff -u`) into hunks.
// File-header lines (---, +++) and "\ No newline at end of file" markers are
// tolerated and ignored.
func ParseUnifiedDiff(patch string) ([]Hunk, error) {
	var hunks []Hunk
	var current *Hunk
	for i, line := range strings.Split(patch, "\n") {
		if strings.HasPrefix(line, "---") || strings.HasPrefix(line, "+++") {
			continue
		}
		if m := hunkHeaderRe.FindStringSubmatch(line); m != nil {
			if current != nil {
				hunks = append(hunks, *current)
			}
			h := Hunk{OldCount: 1, NewCount: 1}
			h.OldStart, _ = strconv.Atoi(m[1])
			if m[2] != "" {
				h.OldCount, _ = strconv.Atoi(m[2])
			}
			h.NewStart, _ = strconv.Atoi(m[3])
			if m[4] != "" {
				h.NewCount, _ = strconv.Atoi(m[4])
			}
			current = &h
			continue
		}
		if current == nil {
			continue
		}
		if line == "" {
			continue
		}
		switch line[0] {
		case ' ', '+', '-':
			current.Lines = append(current.Lines, HunkLine{Kind: line[0], Text: line[1:]})
		case '\\':
			// "\ No newline at end of file" marker; ignored.
		default:
			return nil, fmt.Errorf("line %d: unrecognised diff line %q", i+1, line)
		}
	}
	if current != nil {
		hunks = append(hunks, *current)
	}
	if len(hunks) == 0 {
		return nil, errors.New("no hunks found in patch")
	}
	return hunks, nil
}
