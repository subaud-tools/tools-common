package pageserve

// Uploads: the files a page's box takes (the kit's attachBox) reach serve one
// request each, and serve saves each in a folder the tool names: an image
// asked for as a screenshot as screenshots/shot-<hash>.<ext>, any other file
// as documents/<its own name>. Lifted from diazo, whose plan folders hold them.
//
//	b, err := pageserve.ReadUpload(w, r)
//	rel, err := pageserve.SaveUpload(dir, r.URL.Query().Get("name"), b, r.URL.Query().Get("shot") == "1")
//
// An error from either is an *UploadError when it is the upload's fault, with
// the HTTP status to answer. A tool that has no folder yet (diazo's New plan)
// stages the file with StageUpload and moves it into the folder with Unstage
// once there is one.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// MaxUpload caps one upload: 20 MB (20 MiB).
const MaxUpload = 20 << 20

// UploadError is an upload refused for what it is: too big, or with no name
// to save it under. Code is the HTTP status to answer with.
type UploadError struct {
	Code int
	Msg  string
}

func (e *UploadError) Error() string { return e.Msg }

// shotExt is each image type a screenshot may be, by its sniffed type, with
// the extension it is saved under.
var shotExt = map[string]string{
	"image/png":  "png",
	"image/jpeg": "jpg",
	"image/gif":  "gif",
	"image/webp": "webp",
}

// ReadUpload reads the request's body as one upload, at most MaxUpload
// bytes; over it, an *UploadError of 413 "a file is at most 20 MB".
func ReadUpload(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxUpload))
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		return nil, &UploadError{http.StatusRequestEntityTooLarge, fmt.Sprintf("a file is at most %d MB", MaxUpload>>20)}
	}
	if err != nil {
		return nil, &UploadError{http.StatusBadRequest, err.Error()}
	}
	return b, nil
}

// SaveUpload saves b in dir, through an os.Root on dir so nothing lands
// outside it, and returns its path relative to dir, with slashes. With shot
// and an image's bytes (PNG, JPEG, GIF or WebP, sniffed), it is
// screenshots/shot-<12 hex of its sha256>.<ext>: the same image is always one
// file. Otherwise it is documents/<name>, name's folders taken off; the same
// bytes already there under that name are this file, and a different file
// keeps its name while this one gets -2, then -3, before its extension. A
// name with nothing left of it is an *UploadError of 400.
func SaveUpload(dir, name string, b []byte, shot bool) (string, error) {
	if s, ok := shotName(b); ok && shot {
		rel := "screenshots/" + s
		if err := writeOnce(dir, filepath.FromSlash(rel), b); err != nil {
			return "", err
		}
		return rel, nil
	}
	n, err := uploadName(name)
	if err != nil {
		return "", err
	}
	return writeDoc(dir, n, b)
}

// StageUpload saves b in the flat staging folder dir (made 0700 when
// missing) for a tool that has no folder for it yet, and returns its
// absolute path: with shot and an image's bytes, dir/shot-<hash>.<ext>;
// otherwise dir/<12 hex of its sha256>/<name>, so a document keeps its own
// name. The same file staged again is the same path. Unstage moves it into
// its folder.
func StageUpload(dir, name string, b []byte, shot bool) (string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	rel, ok := shotName(b)
	if !ok || !shot {
		n, err := uploadName(name)
		if err != nil {
			return "", err
		}
		rel = filepath.Join(hash12(b), n)
	}
	if err := writeOnce(dir, rel, b); err != nil {
		return "", err
	}
	return filepath.Join(dir, rel), nil
}

var stagedShot = regexp.MustCompile(`^shot-[0-9a-f]{12}\.(png|jpg|gif|webp)$`)
var stagedDir = regexp.MustCompile(`^[0-9a-f]{12}$`)

// Unstage saves the file StageUpload staged at p in dir into folder as
// SaveUpload does (a staged screenshot to screenshots/, a document to
// documents/ under its own name) and returns its path relative to folder.
// A p that is not a file StageUpload could have made in dir is refused. The
// staged file stays where it is.
func Unstage(dir, p, folder string) (string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	refuse := fmt.Errorf("%q: not a file staged in %s", p, dir)
	if !filepath.IsAbs(p) || filepath.Clean(p) != p {
		return "", refuse
	}
	rel, err := filepath.Rel(dir, p)
	if err != nil {
		return "", refuse
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	shot := len(parts) == 1 && stagedShot.MatchString(parts[0])
	if !shot && (len(parts) != 2 || !stagedDir.MatchString(parts[0]) || parts[1] == ".." || parts[1] == ".") {
		return "", refuse
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }()
	if info, err := root.Lstat(rel); err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s: no such staged file", p)
	}
	b, err := root.ReadFile(rel)
	if err != nil {
		return "", err
	}
	return SaveUpload(folder, parts[len(parts)-1], b, shot)
}

// shotName is b's screenshot name, when b is an image a screenshot may be.
func shotName(b []byte) (string, bool) {
	ext, ok := shotExt[http.DetectContentType(b)]
	if !ok || len(b) == 0 {
		return "", false
	}
	return "shot-" + hash12(b) + "." + ext, true
}

func hash12(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])[:12]
}

// uploadName is an uploaded file's own name with any folders it came with
// taken off, or a 400 when nothing is left of it.
func uploadName(name string) (string, error) {
	name = path.Base(strings.ReplaceAll(name, `\`, "/"))
	if name == "." || name == ".." || name == "/" || strings.ContainsRune(name, 0) {
		return "", &UploadError{http.StatusBadRequest, "name the file: ?name=<its file name>"}
	}
	return name, nil
}

// writeDoc writes b as documents/<name> in dir through an os.Root on dir.
// A file already there with the same bytes is this one: its path comes
// back. A different one keeps its name, and this one gets -2, then -3,
// before its extension.
func writeDoc(dir, name string, b []byte) (string, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }()
	if err := root.Mkdir("documents", 0o775); err != nil && !errors.Is(err, fs.ErrExist) {
		return "", err
	}
	ext := path.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for n := 1; ; n++ {
		try := name
		if n > 1 {
			try = stem + "-" + strconv.Itoa(n) + ext
		}
		rel := filepath.Join("documents", try)
		fh, err := root.OpenFile(rel, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o664)
		if errors.Is(err, fs.ErrExist) {
			if had, err := root.ReadFile(rel); err == nil && bytes.Equal(had, b) {
				return "documents/" + try, nil
			}
			continue
		}
		if err != nil {
			return "", err
		}
		if err := writeClose(fh, b); err != nil {
			_ = root.Remove(rel)
			return "", err
		}
		return "documents/" + try, nil
	}
}

// writeOnce writes b as dir/rel through an os.Root on dir, so nothing
// resolves outside it, making rel's folder when it is missing. A file
// already there is the same bytes, named by their hash: it is left as it is.
func writeOnce(dir, rel string, b []byte) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	if sub := filepath.Dir(rel); sub != "." {
		if err := root.Mkdir(sub, 0o775); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
	}
	fh, err := root.OpenFile(rel, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o664)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := writeClose(fh, b); err != nil {
		_ = root.Remove(rel)
		return err
	}
	return nil
}

func writeClose(fh *os.File, b []byte) error {
	_, err := fh.Write(b)
	if cerr := fh.Close(); err == nil {
		err = cerr
	}
	return err
}
