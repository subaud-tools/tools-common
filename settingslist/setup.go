package settingslist

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
	"time"
)

// Setup puts l into a tool's setup bundle: it returns base plus
// settings/<tool>.json holding Encode(l), and the setup.toml step that places
// that file at ~/.config/kempt/settings/<tool>.json, for the tool to append to
// its manifest. So every tool's list is placed the same way, from one place.
// base may be nil (no other files); a base that already holds the list's path
// is refused, and so is a list Validate refuses.
func Setup(base fs.FS, l List) (fs.FS, string, error) {
	b, err := Encode(l)
	if err != nil {
		return nil, "", err
	}
	name := path.Join(Folder, FileName(l.Tool))
	if base != nil {
		if _, err := fs.Stat(base, name); err == nil {
			return nil, "", fmt.Errorf("settings list %s: the setup bundle already has %s", l.Tool, name)
		}
	}
	step := fmt.Sprintf("\n[[packages.integration.managed-file]]\nfrom = %q\nto = %q\nmode = \"0644\"\n",
		name, "~/.config/kempt/"+name)
	return withFile{base: base, name: name, body: b}, step, nil
}

// withFile is base with one more file, name, holding body: its directories
// list it beside base's own entries.
type withFile struct {
	base fs.FS
	name string
	body []byte
}

func (w withFile) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	if name == w.name {
		return &memFile{Reader: bytes.NewReader(w.body), info: fileInfo{name: path.Base(name), size: int64(len(w.body))}}, nil
	}
	if w.holds(name) {
		entries, err := w.ReadDir(name)
		if err != nil {
			return nil, err
		}
		return &dirFile{info: fileInfo{name: path.Base(name), dir: true}, entries: entries}, nil
	}
	if w.base == nil {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	return w.base.Open(name)
}

// holds says whether dir is one of the added file's directories.
func (w withFile) holds(dir string) bool {
	return dir == "." || strings.HasPrefix(w.name, dir+"/")
}

func (w withFile) ReadDir(name string) ([]fs.DirEntry, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrInvalid}
	}
	var out []fs.DirEntry
	if w.base != nil {
		es, err := fs.ReadDir(w.base, name)
		if err != nil && (!errors.Is(err, fs.ErrNotExist) || !w.holds(name)) {
			return nil, err
		}
		out = es
	} else if !w.holds(name) {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrNotExist}
	}
	if !w.holds(name) {
		return out, nil
	}
	rest := strings.TrimPrefix(w.name, name+"/")
	if name == "." {
		rest = w.name
	}
	first, deeper, _ := strings.Cut(rest, "/")
	if slices.ContainsFunc(out, func(e fs.DirEntry) bool { return e.Name() == first }) {
		return out, nil // a base directory already on the way to the file
	}
	info := fileInfo{name: first, size: int64(len(w.body)), dir: deeper != ""}
	out = append(out, fs.FileInfoToDirEntry(info))
	slices.SortFunc(out, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return out, nil
}

type fileInfo struct {
	name string
	size int64
	dir  bool
}

func (i fileInfo) Name() string { return i.name }
func (i fileInfo) Size() int64 {
	if i.dir {
		return 0
	}
	return i.size
}

func (i fileInfo) Mode() fs.FileMode {
	if i.dir {
		return fs.ModeDir | 0o555
	}
	return 0o444
}
func (fileInfo) ModTime() time.Time { return time.Time{} }
func (i fileInfo) IsDir() bool      { return i.dir }
func (fileInfo) Sys() any           { return nil }

type memFile struct {
	*bytes.Reader
	info fileInfo
}

func (f *memFile) Stat() (fs.FileInfo, error) { return f.info, nil }
func (f *memFile) Close() error               { return nil }

type dirFile struct {
	info    fileInfo
	entries []fs.DirEntry
	off     int
}

func (d *dirFile) Stat() (fs.FileInfo, error) { return d.info, nil }
func (d *dirFile) Close() error               { return nil }
func (d *dirFile) Read([]byte) (int, error) {
	return 0, &fs.PathError{Op: "read", Path: d.info.name, Err: fs.ErrInvalid}
}

func (d *dirFile) ReadDir(n int) ([]fs.DirEntry, error) {
	rest := d.entries[d.off:]
	if n <= 0 {
		d.off = len(d.entries)
		return rest, nil
	}
	if len(rest) == 0 {
		return nil, io.EOF
	}
	n = min(n, len(rest))
	d.off += n
	return rest[:n], nil
}
