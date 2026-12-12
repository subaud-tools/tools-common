package page

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	tools "github.com/subaud-tools/tools-common"
)

// LookPath is the one file that holds every page's look, light or dark:
// ~/.config/subaud/pages.json, {"look": "light" | "dark" | "system"}, written
// by your kempt layer (Layers, Pages).
func LookPath() string { return filepath.Join(tools.ConfigDir("subaud"), "pages.json") }

// Look is the look LookPath holds: "light" or "dark", else "" (no file, one
// that doesn't read, or "system"), which follows the system.
func Look() string {
	b, err := os.ReadFile(LookPath())
	if err != nil {
		return ""
	}
	var f struct {
		Look string `json:"look"`
	}
	if json.Unmarshal(b, &f) != nil {
		return ""
	}
	if f.Look == "light" || f.Look == "dark" {
		return f.Look
	}
	return ""
}

// bootName is the kit's boot script, served with the look filled in.
const bootName = "boot.js"

// lookLine is boot.js's statement the page server fills in.
const lookLine = "var look = '';"

// openBoot is the kit's boot.js with its look line set to Look(), read now:
// a zero ModTime, so http.FileServerFS sends no Last-Modified and the browser
// asks again on each load.
func openBoot(kit fs.FS) (fs.File, error) {
	b, err := fs.ReadFile(kit, bootName)
	if err != nil {
		return nil, err
	}
	b = bytes.Replace(b, []byte(lookLine), []byte("var look = '"+Look()+"';"), 1)
	return &memFile{Reader: bytes.NewReader(b), name: bootName, size: int64(len(b))}, nil
}

// memFile is a file served from memory.
type memFile struct {
	*bytes.Reader
	name string
	size int64
}

func (f *memFile) Stat() (fs.FileInfo, error) { return f, nil }
func (f *memFile) Close() error               { return nil }
func (f *memFile) Name() string               { return f.name }
func (f *memFile) Size() int64                { return f.size }
func (*memFile) Mode() fs.FileMode            { return 0o444 }
func (*memFile) ModTime() time.Time           { return time.Time{} }
func (*memFile) IsDir() bool                  { return false }
func (*memFile) Sys() any                     { return nil }
