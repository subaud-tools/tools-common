package settingslist

import (
	"bytes"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
)

// managedFiles reads step's [[packages.integration.managed-file]] tables, each
// a map of its key = "value" lines: the TOML the step text is, read without a
// TOML module (the root module stays stdlib-only).
func managedFiles(t *testing.T, step string) []map[string]string {
	t.Helper()
	var out []map[string]string
	for _, line := range strings.Split(step, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "":
		case line == "[[packages.integration.managed-file]]":
			out = append(out, map[string]string{})
		case len(out) > 0 && strings.Contains(line, " = "):
			k, v, _ := strings.Cut(line, " = ")
			if len(v) < 2 || v[0] != '"' || v[len(v)-1] != '"' {
				t.Fatalf("value of %s is not a TOML string: %s", k, v)
			}
			out[len(out)-1][k] = v[1 : len(v)-1]
		default:
			t.Fatalf("step line is not TOML this test knows: %q", line)
		}
	}
	return out
}

func TestSetup(t *testing.T) {
	cast := List{Tool: "cast", Section: "cast", Settings: []Setting{
		{Key: "open_in", Name: "Open in", Line: "where the picker opens a session",
			File: "~/.config/cast/config.toml", Path: "open_in", Kind: Text, Default: "terminal"},
	}}
	base := fstest.MapFS{"skills/cast/SKILL.md": {Data: []byte("skill")}}
	files, step, err := Setup(base, cast)
	if err != nil {
		t.Fatal(err)
	}
	want, err := Encode(cast)
	if err != nil {
		t.Fatal(err)
	}
	got, err := fs.ReadFile(files, "settings/cast.json")
	if err != nil || !bytes.Equal(got, want) {
		t.Errorf("settings/cast.json = %q, %v; want Encode's bytes", got, err)
	}
	if b, err := fs.ReadFile(files, "skills/cast/SKILL.md"); err != nil || string(b) != "skill" {
		t.Errorf("base file = %q, %v", b, err)
	}
	// A whole fs.FS, so setupbundle.Build's walk finds both files, with or without a base.
	if err := fstest.TestFS(files, "settings/cast.json", "skills/cast/SKILL.md"); err != nil {
		t.Error(err)
	}
	if only, _, err := Setup(nil, cast); err != nil {
		t.Error(err)
	} else if err := fstest.TestFS(only, "settings/cast.json"); err != nil {
		t.Error(err)
	}
	mf := managedFiles(t, step)
	wantStep := map[string]string{"from": "settings/cast.json", "to": "~/.config/kempt/settings/cast.json", "mode": "0644"}
	if len(mf) != 1 || len(mf[0]) != 3 || mf[0]["from"] != wantStep["from"] || mf[0]["to"] != wantStep["to"] || mf[0]["mode"] != wantStep["mode"] {
		t.Errorf("step %q = %v, want one managed-file %v", step, mf, wantStep)
	}

	bad := cast
	bad.Settings = []Setting{{Key: "open_in"}}
	if _, _, err := Setup(base, bad); err == nil || err.Error() != Validate(bad).Error() {
		t.Errorf("invalid list: err = %v, want Validate's", err)
	}

	clash := fstest.MapFS{"settings/cast.json": {Data: []byte("{}")}}
	if _, _, err := Setup(clash, cast); err == nil {
		t.Error("a base already holding settings/cast.json was not refused")
	}
}
