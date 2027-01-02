package pageserve

import (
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
