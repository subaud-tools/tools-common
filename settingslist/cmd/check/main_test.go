package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/subaud-tools/tools-common/settingslist"
	"github.com/subaud-tools/tools-common/testenv"
)

// TestMain keeps the tests out of the machine's live setup (testenv).
func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }

func pages() settingslist.List {
	return settingslist.List{Tool: "pages", Section: "Pages", Settings: []settingslist.Setting{
		{Key: "look", Name: "Light or dark", Line: "the look of every tool's page",
			File: "~/.config/subaud/pages.json", Path: "look", Kind: settingslist.Choice,
			Options: []settingslist.Option{{Value: "system", Label: "Follow the system"}, {Value: "light", Label: "Light"}}, Default: "system"},
	}}
}

func write(t *testing.T, dir, name string, b []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestCheck(t *testing.T) {
	good, err := settingslist.Encode(pages())
	if err != nil {
		t.Fatal(err)
	}
	t.Run("good folder", func(t *testing.T) {
		dir := t.TempDir()
		write(t, dir, "pages.json", good)
		var out bytes.Buffer
		if code := run([]string{dir}, &out); code != 0 {
			t.Errorf("exit %d: %s", code, out.String())
		}
	})
	for _, c := range []struct{ name, body string }{
		{"missing Line", strings.Replace(string(good), `"line": "the look of every tool's page"`, `"line": ""`, 1)},
		{"other spacing", strings.ReplaceAll(string(good), "  ", "    ")},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			write(t, dir, "pages.json", []byte(c.body))
			var out bytes.Buffer
			if code := run([]string{dir}, &out); code != 1 {
				t.Errorf("exit %d, want 1: %s", code, out.String())
			}
			if !strings.Contains(out.String(), "pages.json") {
				t.Errorf("output %q does not name pages.json", out.String())
			}
		})
	}
}
