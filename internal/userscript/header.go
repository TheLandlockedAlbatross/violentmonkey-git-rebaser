// Package userscript parses the metadata header block of a userscript file.
//
// A userscript header is a contiguous block of comment lines bounded by
// `// ==UserScript==` and `// ==/UserScript==`. Each interior line is of the
// form `// @<field> <value>`.
package userscript

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"strings"
)

// Header is a parsed userscript metadata header.
// Fields holds every directive in the order it appeared; convenience accessors
// expose the most common ones.
type Header struct {
	Name      string
	Namespace string
	Version   string
	Fields    []Field // in source order; includes Name/Namespace/Version
}

// Field is one `// @<name> <value>` directive.
type Field struct {
	Name  string
	Value string
}

// ErrNoHeader is returned when no `// ==UserScript==` block is present.
var ErrNoHeader = errors.New("userscript: no ==UserScript== header found")

// Parse extracts the header block from a userscript file's contents.
// Lines outside the header block are ignored.
func Parse(content []byte) (*Header, error) {
	sc := bufio.NewScanner(bytes.NewReader(content))
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)

	inBlock := false
	h := &Header{}
	for sc.Scan() {
		line := sc.Text()
		trimmed := strings.TrimSpace(line)
		if !inBlock {
			if trimmed == "// ==UserScript==" {
				inBlock = true
			}
			continue
		}
		if trimmed == "// ==/UserScript==" {
			return h, nil
		}
		name, value, ok := parseDirective(trimmed)
		if !ok {
			continue // comment lines without `@field` are tolerated
		}
		h.Fields = append(h.Fields, Field{Name: name, Value: value})
		switch name {
		case "name":
			if h.Name == "" {
				h.Name = value
			}
		case "namespace":
			if h.Namespace == "" {
				h.Namespace = value
			}
		case "version":
			if h.Version == "" {
				h.Version = value
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("userscript: scan: %w", err)
	}
	if !inBlock {
		return nil, ErrNoHeader
	}
	// Reached EOF without seeing the closing marker; return what we have.
	return h, nil
}

// parseDirective parses `// @<name>   <value>` and returns name, value, true.
// Returns ok=false for any line that isn't a directive.
func parseDirective(line string) (name, value string, ok bool) {
	if !strings.HasPrefix(line, "//") {
		return "", "", false
	}
	rest := strings.TrimLeft(line[2:], " \t")
	if !strings.HasPrefix(rest, "@") {
		return "", "", false
	}
	rest = rest[1:]
	// Split on the first run of whitespace.
	i := strings.IndexAny(rest, " \t")
	if i < 0 {
		return rest, "", true
	}
	name = rest[:i]
	value = strings.TrimSpace(rest[i:])
	return name, value, true
}

// Get returns the value of the first field with the given name, or "" if absent.
func (h *Header) Get(name string) string {
	for _, f := range h.Fields {
		if f.Name == name {
			return f.Value
		}
	}
	return ""
}

// All returns every value for the given field name, in source order.
func (h *Header) All(name string) []string {
	var out []string
	for _, f := range h.Fields {
		if f.Name == name {
			out = append(out, f.Value)
		}
	}
	return out
}
