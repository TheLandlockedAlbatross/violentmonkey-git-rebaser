// Package vmexport reads Violentmonkey export-zip files.
//
// A Violentmonkey export-zip is a flat collection of <script-name>.user.js
// entries at the zip root, plus an internal `violentmonkey` metadata file
// holding cross-script state. Only the .user.js entries are exposed here.
package vmexport

import (
	"archive/zip"
	"fmt"
	"io"
	"strings"

	"github.com/TheLandlockedAlbatross/violentmonkey-git-rebaser/internal/userscript"
)

// Script is one userscript entry from an export-zip.
type Script struct {
	Filename string // the entry name within the zip, e.g. "MyScript.user.js"
	Content  []byte
	Header   *userscript.Header
}

// Open opens an export-zip at path and returns all .user.js entries.
// Each entry's header is parsed; entries with no valid header are skipped
// with no error (e.g. the internal `violentmonkey` metadata file).
func Open(path string) ([]Script, error) {
	r, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("vmexport: open %q: %w", path, err)
	}
	defer r.Close()

	var out []Script
	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if !strings.HasSuffix(f.Name, ".user.js") {
			continue
		}
		body, err := readZipEntry(f)
		if err != nil {
			return nil, fmt.Errorf("vmexport: read %q: %w", f.Name, err)
		}
		h, err := userscript.Parse(body)
		if err != nil {
			// Not a userscript despite the extension; skip silently.
			continue
		}
		out = append(out, Script{
			Filename: f.Name,
			Content:  body,
			Header:   h,
		})
	}
	return out, nil
}

// FindByName returns the script whose @name field equals name.
// Returns an error if zero or multiple scripts match.
func FindByName(scripts []Script, name string) (*Script, error) {
	var matches []*Script
	for i := range scripts {
		if scripts[i].Header.Name == name {
			matches = append(matches, &scripts[i])
		}
	}
	switch len(matches) {
	case 0:
		var names []string
		for _, s := range scripts {
			names = append(names, s.Header.Name)
		}
		return nil, fmt.Errorf("vmexport: no script with @name %q (available: %s)", name, strings.Join(names, ", "))
	case 1:
		return matches[0], nil
	default:
		return nil, fmt.Errorf("vmexport: multiple scripts with @name %q (%d matches)", name, len(matches))
	}
}

func readZipEntry(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}
