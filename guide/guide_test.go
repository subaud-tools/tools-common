package guide

import (
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
)

// The embedded content loads and passes every rule, and every family tool
// has a file.
func TestContentIsValid(t *testing.T) {
	tl, err := Tools()
	if err != nil {
		t.Fatal(err)
	}
	if len(tl) == 0 {
		t.Fatal("no tool files")
	}
	have := map[string]bool{}
	for _, x := range tl {
		have[x.Name] = true
	}
	for _, name := range Family {
		if !have[name] {
			t.Errorf("%s has no file in guide/tools", name)
		}
	}
}

const goodTool = `---
name: diazo
summary: The planning page.
weight: core
asks:
  - Plan this with diazo.
  - What waits on me in diazo?
---

## When to reach for it

A change with a real choice in it.

## When to skip it

A one-line fix.

## Where it sits

First.

## Pointers

- Answer on the page.
`

// Each rule a file can break is caught, naming the file.
func TestValidationCatches(t *testing.T) {
	cases := []struct {
		name, file, body, want string
	}{
		{"core tool without pointers", "tools/diazo.md", strings.Replace(goodTool, "## Pointers\n\n- Answer on the page.\n", "", 1), "Pointers"},
		{"tool without when to skip", "tools/diazo.md", strings.Replace(goodTool, "## When to skip it\n\nA one-line fix.\n\n", "", 1), "When to skip it"},
		{"tool without summary", "tools/diazo.md", strings.Replace(goodTool, "summary: The planning page.\n", "", 1), "summary"},
		{"tool without asks", "tools/diazo.md", strings.Replace(goodTool, "  - Plan this with diazo.\n  - What waits on me in diazo?\n", "", 1), "asks"},
		{"user told to type a command", "tools/diazo.md", strings.Replace(goodTool, "- Answer on the page.", "```\ndiazo serve\n```", 1), "family command"},
		{"angle-bracket placeholder in prose", "tools/diazo.md", strings.Replace(goodTool, "A one-line fix.", "A fix to <file>.", 1), "placeholder"},
		{"angle-bracket placeholder in an ask", "tools/diazo.md", strings.Replace(goodTool, "Plan this with diazo.", "Plan this with diazo: <idea>.", 1), "placeholder"},
		{"angle-bracket placeholder in fit", "fit.md", "# How they fit\n\nAsk about <topic>.\n", "placeholder"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fsys := fstest.MapFS{
				"tools/diazo.md": {Data: []byte(goodTool)},
				"fit.md":         {Data: []byte("# How they fit\n")},
				"words.md":       {Data: []byte("# Words\n")},
			}
			if _, err := load(fsys); err != nil {
				t.Fatalf("good content refused: %v", err)
			}
			fsys[c.file] = &fstest.MapFile{Data: []byte(c.body)}
			_, err := load(fsys)
			if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), c.file) {
				t.Fatalf("got %v, want an error naming %s and %q", err, c.file, c.want)
			}
		})
	}
}

// Placeholders written ‹like this›, and <tags> inside code, pass.
func TestPlaceholdersInCodePass(t *testing.T) {
	fsys := fstest.MapFS{
		"tools/diazo.md": {Data: []byte(strings.Replace(goodTool, "A one-line fix.", "A fix to ‹file›, or `<file>` in code.", 1))},
		"fit.md":         {Data: []byte("# How they fit\n\n```\n<b>tag</b>\n```\n")},
		"words.md":       {Data: []byte("# Words\n")},
	}
	if _, err := load(fsys); err != nil {
		t.Fatal(err)
	}
}

// Named finds family tools by whole word, so diazo_open names diazo and
// "scratched" names nothing.
func TestNamed(t *testing.T) {
	got := strings.Join(Named("Ask diazo, then `galley_open`; scratched kempts muster."), ",")
	if !regexp.MustCompile(`^diazo,galley,muster$`).MatchString(got) {
		t.Fatalf("got %s", got)
	}
}
