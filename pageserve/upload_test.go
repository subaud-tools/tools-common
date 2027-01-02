package pageserve

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// images are the smallest bodies http.DetectContentType names as each image
// type a screenshot may be, with the extension each is saved under.
var images = map[string][]byte{
	"png":  []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"),
	"jpg":  []byte("\xff\xd8\xff\xe0\x00\x10JFIF"),
	"gif":  []byte("GIF89a\x01\x00\x01\x00"),
	"webp": []byte("RIFF\x10\x00\x00\x00WEBPVP8 "),
}

func save(t *testing.T, dir, name string, b []byte, shot bool) string {
	t.Helper()
	p, err := SaveUpload(dir, name, b, shot)
	if err != nil {
		t.Fatalf("SaveUpload(%q): %v", name, err)
	}
	return p
}

func TestSaveUploadSavesEachImageTypeAsAScreenshot(t *testing.T) {
	dir := t.TempDir()
	for ext, b := range images {
		p := save(t, dir, "pasted."+ext, b, true)
		if !strings.HasPrefix(p, "screenshots/shot-") || !strings.HasSuffix(p, "."+ext) || len(p) != len("screenshots/shot-")+12+1+len(ext) {
			t.Errorf("%s: path %q, want screenshots/shot-<12 hex>.%s", ext, p, ext)
		}
		if got, err := os.ReadFile(filepath.Join(dir, p)); err != nil || !bytes.Equal(got, b) {
			t.Errorf("%s: file %s holds %q, %v", ext, p, got, err)
		}
	}
}

func TestSaveUploadTheSameScreenshotTwiceIsOneFile(t *testing.T) {
	dir := t.TempDir()
	a := save(t, dir, "a.png", images["png"], true)
	b := save(t, dir, "b.png", images["png"], true)
	if a != b {
		t.Fatalf("paths %q and %q, want one", a, b)
	}
	if es, _ := os.ReadDir(filepath.Join(dir, "screenshots")); len(es) != 1 {
		t.Fatalf("screenshots holds %d files, want 1", len(es))
	}
}

func TestSaveUploadSavesADocumentUnderItsOwnName(t *testing.T) {
	dir := t.TempDir()
	body := []byte("%PDF-1.7 the statement of work")
	if p := save(t, dir, "SOW v2.pdf", body, true); p != "documents/SOW v2.pdf" {
		t.Fatalf("path %q, want documents/SOW v2.pdf", p)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "documents", "SOW v2.pdf")); err != nil || !bytes.Equal(got, body) {
		t.Fatalf("file holds %q, %v", got, err)
	}
	// An image not asked for as a screenshot is a document like any other.
	if p := save(t, dir, "logo.png", images["png"], false); p != "documents/logo.png" {
		t.Fatalf("path %q, want documents/logo.png", p)
	}
}

func TestSaveUploadGivesADifferentFileWithTheSameNameANumber(t *testing.T) {
	dir := t.TempDir()
	var got []string
	for _, body := range []string{"a,b\n", "c,d\n", "e,f\n", "c,d\n"} {
		got = append(got, save(t, dir, "import.csv", []byte(body), false))
	}
	want := []string{"documents/import.csv", "documents/import-2.csv", "documents/import-3.csv", "documents/import-2.csv"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("paths %v, want %v", got, want)
	}
}

func TestSaveUploadKeepsOnlyTheNamesBase(t *testing.T) {
	dir := t.TempDir()
	for name, want := range map[string]string{"../../x.txt": "documents/x.txt", `a\b.txt`: "documents/b.txt", `..\\y.txt`: "documents/y.txt"} {
		if p := save(t, dir, name, []byte(name), false); p != want {
			t.Errorf("%q: path %q, want %q", name, p, want)
		}
	}
	for _, name := range []string{"", "..", "/", "a\x00b"} {
		_, err := SaveUpload(dir, name, []byte("x"), false)
		var ue *UploadError
		if !errors.As(err, &ue) || ue.Code != http.StatusBadRequest {
			t.Errorf("%q: %v, want a 400 UploadError", name, err)
		}
	}
}

func TestSaveUploadCannotWriteThroughASymlinkOutOfTheFolder(t *testing.T) {
	for _, sub := range []string{"screenshots", "documents"} {
		dir, out := t.TempDir(), t.TempDir()
		if err := os.Symlink(out, filepath.Join(dir, sub)); err != nil {
			t.Fatal(err)
		}
		if p, err := SaveUpload(dir, "x.txt", images["png"], sub == "screenshots"); err == nil {
			t.Errorf("%s: saved %s through a symlink out of the folder", sub, p)
		}
		if es, _ := os.ReadDir(out); len(es) != 0 {
			t.Errorf("%s: wrote %d files outside the folder", sub, len(es))
		}
	}
}

func TestReadUploadRefusesAFileOver20MB(t *testing.T) {
	read := func(n int) ([]byte, error) {
		r := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(make([]byte, n)))
		return ReadUpload(httptest.NewRecorder(), r)
	}
	if b, err := read(20 << 20); err != nil || len(b) != 20<<20 {
		t.Fatalf("20 MB: %d bytes, %v", len(b), err)
	}
	_, err := read(20<<20 + 1)
	var ue *UploadError
	if !errors.As(err, &ue) || ue.Code != http.StatusRequestEntityTooLarge || ue.Error() != "a file is at most 20 MB" {
		t.Fatalf("over 20 MB: %v, want 413 a file is at most 20 MB", err)
	}
}

func TestStageUploadKeepsADocumentsNameAndUnstageMovesEachIntoItsFolder(t *testing.T) {
	stage := filepath.Join(t.TempDir(), "launch")
	shot, err := StageUpload(stage, "pasted.png", images["png"], true)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(shot) != stage || !strings.HasPrefix(filepath.Base(shot), "shot-") {
		t.Fatalf("screenshot staged at %q, want %s/shot-<hash>.png", shot, stage)
	}
	pdf := []byte("%PDF-1.7 notes")
	doc, err := StageUpload(stage, "../Notes.pdf", pdf, true)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(doc) != "Notes.pdf" || filepath.Dir(filepath.Dir(doc)) != stage || len(filepath.Base(filepath.Dir(doc))) != 12 {
		t.Fatalf("document staged at %q, want %s/<12 hex>/Notes.pdf", doc, stage)
	}
	// The same document again is the same file; a different one of the same
	// name is another.
	if again, _ := StageUpload(stage, "Notes.pdf", pdf, false); again != doc {
		t.Fatalf("staged again at %q, want %q", again, doc)
	}
	other, err := StageUpload(stage, "Notes.pdf", []byte("%PDF-1.7 other"), false)
	if err != nil || other == doc || filepath.Base(other) != "Notes.pdf" {
		t.Fatalf("a different Notes.pdf staged at %q (%v), want its own folder", other, err)
	}

	folder := t.TempDir()
	for _, c := range []struct{ p, want string }{{shot, "screenshots/" + filepath.Base(shot)}, {doc, "documents/Notes.pdf"}, {other, "documents/Notes-2.pdf"}} {
		p, want := c.p, c.want
		got, err := Unstage(stage, p, folder)
		if err != nil || got != want {
			t.Errorf("Unstage(%s): %q, %v, want %q", p, got, err, want)
		}
	}
	for name, want := range map[string]string{"Notes.pdf": string(pdf), "Notes-2.pdf": "%PDF-1.7 other"} {
		if b, err := os.ReadFile(filepath.Join(folder, "documents", name)); err != nil || string(b) != want {
			t.Fatalf("documents/%s holds %q (%v), want its own %q", name, b, err, want)
		}
	}
}

func TestUnstageRefusesAPathItDidNotStage(t *testing.T) {
	stage := filepath.Join(t.TempDir(), "launch")
	if _, err := StageUpload(stage, "a.png", images["png"], true); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "shot-aaaaaaaaaaaa.png")
	if err := os.WriteFile(outside, images["png"], 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "advert.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{
		outside,
		filepath.Join(stage, "shot-000000000000.png"),
		filepath.Join(stage, "..", "launch", "advert.json"),
		filepath.Join(stage, "advert.json"),
		filepath.Join(stage, "a", "b", "c.txt"),
		"launch/shot.png",
	} {
		if got, err := Unstage(stage, p, t.TempDir()); err == nil {
			t.Errorf("%s: unstaged as %q, want refused", p, got)
		}
	}
}
