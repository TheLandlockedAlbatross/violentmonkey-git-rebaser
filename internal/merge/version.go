package merge

import (
	"fmt"
	"regexp"
)

var versionLineRe = regexp.MustCompile(`(?m)^(//\s*@version\s+)(\S+)([^\n]*)$`)

// TagVersion appends suffix to the value of the first `// @version <X>` line.
// If suffix is empty, content is returned unchanged. If the version line is
// missing, content is returned unchanged with an error. The surrounding
// whitespace on the line is preserved.
func TagVersion(content []byte, suffix string) ([]byte, error) {
	if suffix == "" {
		return content, nil
	}
	if !versionLineRe.Match(content) {
		return content, fmt.Errorf("no `// @version` line found")
	}
	replaced := false
	out := versionLineRe.ReplaceAllFunc(content, func(match []byte) []byte {
		if replaced {
			return match
		}
		replaced = true
		groups := versionLineRe.FindSubmatch(match)
		return []byte(string(groups[1]) + string(groups[2]) + suffix + string(groups[3]))
	})
	return out, nil
}

// ReadVersion returns the value of the first `// @version <X>` line.
func ReadVersion(content []byte) (string, error) {
	m := versionLineRe.FindSubmatch(content)
	if m == nil {
		return "", fmt.Errorf("no `// @version` line found")
	}
	return string(m[2]), nil
}
