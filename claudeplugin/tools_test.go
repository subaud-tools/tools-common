package claudeplugin

import (
	"bytes"
	"io/fs"
	"maps"
	"testing"
)

func TestToolPluginHoldsItsSkills(t *testing.T) {
	skill, ref := []byte("---\nname: diazo\n---\n"), []byte("# kinds\n")
	plugin, err := ToolPlugin("diazo", map[string]map[string][]byte{
		"diazo":    {"SKILL.md": skill, "references/kinds.md": ref},
		"planning": {"SKILL.md": skill},
	})
	if err != nil {
		t.Fatal(err)
	}
	spec, ok := Tool("diazo")
	if !ok {
		t.Fatal("diazo is not in Tools")
	}
	rendered, err := Render(spec)
	if err != nil {
		t.Fatal(err)
	}
	want := maps.Clone(rendered)
	want["skills/diazo/SKILL.md"] = skill
	want["skills/diazo/references/kinds.md"] = ref
	want["skills/planning/SKILL.md"] = skill
	got := Files{}
	err = fs.WalkDir(plugin, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		got[p], err = fs.ReadFile(plugin, p)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if !maps.EqualFunc(got, want, bytes.Equal) {
		t.Errorf("plugin = %q, want %q", got, want)
	}

	if _, err := ToolPlugin("nope", nil); err == nil {
		t.Error("a tool that is not in Tools got a plugin")
	}
}
