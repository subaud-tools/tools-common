package wire

import (
	"errors"
	"net/http"
	"strings"
	"testing"
)

// A reader refused a layer is answered 403, whichever way sharing ended,
// and each code reads as itself.
func TestLayerCodesAre403(t *testing.T) {
	for _, code := range []string{CodeNoSharedWorkspace, CodeNotShared} {
		if got := StatusOf(code); got != http.StatusForbidden {
			t.Errorf("StatusOf(%s) = %d, want 403", code, got)
		}
		if err := LayerRefusal(code); !errors.Is(err, &Error{Code: code}) || err.Message == "" {
			t.Errorf("LayerRefusal(%s) = %v, want that code with a message", code, err)
		}
	}
	if CodeNoSharedWorkspace != "no_shared_workspace" || CodeNotShared != "not_shared" {
		t.Errorf("codes %q and %q", CodeNoSharedWorkspace, CodeNotShared)
	}
}

// A layer's name follows kempt's entry-name rule: letters, digits, _ and -.
func TestCheckLayerName(t *testing.T) {
	for _, ok := range []string{"base", "My_layer-2", "a", strings.Repeat("x", MaxLayerName)} {
		if err := CheckLayerName(ok); err != nil {
			t.Errorf("CheckLayerName(%q) = %v", ok, err)
		}
	}
	for _, bad := range []string{"", "a b", "a/b", "a.b", "..", "é", strings.Repeat("x", MaxLayerName+1)} {
		if err := CheckLayerName(bad); !errors.Is(err, &Error{Code: CodeBadRequest}) {
			t.Errorf("CheckLayerName(%q) = %v, want bad_request", bad, err)
		}
	}
}

// A version's files each name a good path, size and SHA-256, once.
func TestCheckLayerFiles(t *testing.T) {
	sha := strings.Repeat("a", 64)
	good := []LayerFile{{Path: "kempt.toml", SHA256: sha, Size: 3, Mode: 0o644}}
	if err := CheckLayerFiles(good); err != nil {
		t.Fatal(err)
	}
	for name, files := range map[string][]LayerFile{
		"none":      nil,
		"bad path":  {{Path: "../x", SHA256: sha}},
		"bad sha":   {{Path: "x", SHA256: "AB"}},
		"too big":   {{Path: "x", SHA256: sha, Size: MaxFileBytes + 1}},
		"negative":  {{Path: "x", SHA256: sha, Size: -1}},
		"twice":     {{Path: "x", SHA256: sha}, {Path: "x", SHA256: sha}},
		"with link": {{Path: "x", SHA256: sha, Link: &FileLink{URL: "u"}}},
	} {
		if err := CheckLayerFiles(files); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestLayerPath(t *testing.T) {
	if got := LayerPath(LayerOpPublish); got != "/api/layers/publish" {
		t.Errorf("LayerPath = %q", got)
	}
	if len(LayerOp("").Values()) != 12 {
		t.Errorf("ops %v", LayerOp("").Values())
	}
}
