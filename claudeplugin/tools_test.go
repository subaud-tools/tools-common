package claudeplugin

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"maps"
	"reflect"
	"slices"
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

// TestPublishedIsTodaysTen: the plugins repo renders what Published lists, so
// a tool with only skills stays out of it.
func TestPublishedIsTodaysTen(t *testing.T) {
	names := func(specs []Spec) []string {
		var ns []string
		for _, s := range specs {
			ns = append(ns, s.Name)
		}
		return ns
	}
	ten := []string{"diazo", "muster", "galley", "cull", "imprint", "sift", "casebook", "kempt", "muda", "creel"}
	if got := names(Published()); !slices.Equal(got, ten) {
		t.Errorf("Published = %v, want %v", got, ten)
	}
	if got, want := names(Tools()), slices.Concat(ten, []string{"cast", "billet"}); !slices.Equal(got, want) {
		t.Errorf("Tools = %v, want %v", got, want)
	}
}

func TestToolPluginForCastAndBillet(t *testing.T) {
	for _, name := range []string{"cast", "billet"} {
		plugin, err := ToolPlugin(name, map[string]map[string][]byte{name: {"SKILL.md": []byte("skill")}})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		err = fs.WalkDir(plugin, ".", func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				got = append(got, p)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		if want := []string{".claude-plugin/plugin.json", "skills/" + name + "/SKILL.md"}; !slices.Equal(got, want) {
			t.Errorf("%s: files %v, want %v", name, got, want)
		}
	}
}

const (
	musterServer = `{"file": "~/.claude.json", "merge": {"mcpServers": {"muster": {"type": "stdio", "command": "muster", "args": ["mcp"], "env": {}}}}, "remove": ["mcpServers.muster-channel"]}`
	musterAllow  = `{"file": "~/.claude/settings.json", "merge": {"permissions": {"allow": ["mcp__muster"]}}}`
	musterHooks  = `{"file": "~/.claude/settings.json",
		"merge": {"hooks": {"Stop": [{"hooks": [{"type": "command", "command": "~/.local/bin/muster hook Stop claude"}]}]}},
		"remove-hooks": [{"event": "Stop", "commands": ["muster hook Stop claude", "~/.local/bin/muster hook Stop claude"]}]}`
	casebookHook = `{"file": "~/.claude/settings.json", "merge": {"hooks": {"PostToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "~/.local/bin/casebook record --harness claude"}]}]}}}`
	casebookBare = `{"file": "~/.claude.json", "remove": ["mcpServers.casebook"]}`
	marketplace  = `"extraKnownMarketplaces": {"subaud-tools": {"source": {"source": "github", "repo": "subaud-tools/plugins"}, "autoUpdate": true}}`
)

// TestWithoutPluginKeepsRemovalsAndHooks: the entries are those of the tools'
// own declarations. TOML decoders give them as []any (muster's) or as
// []map[string]any (tackle's and casebook's), and each gets its own back.
func TestWithoutPluginKeepsRemovalsAndHooks(t *testing.T) {
	for _, tc := range []struct {
		name, tool, entries string
		want                string // "" when nothing is left
	}{
		{
			"muster", "muster",
			`[` + musterServer + `, {"file": "~/.claude/settings.json", "merge": {` + marketplace + `, "enabledPlugins": {"muster@subaud-tools": true}}, "remove": ["extraKnownMarketplaces.muster", "enabledPlugins.muster@muster"]}, ` + musterAllow + `, ` + musterHooks + `]`,
			`[` + musterServer + `, {"file": "~/.claude/settings.json", "remove": ["extraKnownMarketplaces.muster", "enabledPlugins.muster@muster"]}, ` + musterAllow + `, ` + musterHooks + `]`,
		},
		{
			"casebook", "casebook",
			`[` + casebookHook + `, {"file": "~/.claude/settings.json", "merge": {` + marketplace + `, "enabledPlugins": {"casebook@subaud-tools": true}}, "remove": ["extraKnownMarketplaces.casebook", "enabledPlugins.casebook@casebook"]}, ` + casebookBare + `, {"file": "~/.pi/agent/channels.json", "merge": {"channelServers": {"casebook": {"command": "casebook", "args": ["channel"], "shared": true}}}}]`,
			`[` + casebookHook + `, {"file": "~/.claude/settings.json", "remove": ["extraKnownMarketplaces.casebook", "enabledPlugins.casebook@casebook"]}, ` + casebookBare + `]`,
		},
		{
			"others in the same entry stay", "muster",
			`[{"file": "f", "merge": {"extraKnownMarketplaces": {"mine": {}, "subaud-tools": {}}, "enabledPlugins": {"mine@mine": true, "muster@subaud-tools": true}, "channelServers": {"muster": {}, "muster-channel": {}}}}]`,
			`[{"file": "f", "merge": {"extraKnownMarketplaces": {"mine": {}}, "enabledPlugins": {"mine@mine": true}, "channelServers": {"muster": {}}}}]`,
		},
		{
			"nothing left, arrays set", "creel",
			`[{"file": "~/.claude/settings.json", "arrays": "replace", "merge": {` + marketplace + `, "enabledPlugins": {"creel@subaud-tools": true}}}]`,
			"",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var list, wantList []any
			decode(t, tc.entries, &list)
			var maps, wantMaps []map[string]any
			decode(t, tc.entries, &maps)
			want := map[string]any{"description": "d"}
			wantTyped := map[string]any{"description": "d"}
			if tc.want != "" {
				decode(t, tc.want, &wantList)
				decode(t, tc.want, &wantMaps)
				want["json-merge"], wantTyped["json-merge"] = wantList, wantMaps
			}
			got := map[string]any{"description": "d", "json-merge": list}
			WithoutPlugin(got, tc.tool)
			if !reflect.DeepEqual(got, want) {
				t.Errorf("[]any: got %v, want %v", got, want)
			}
			got = map[string]any{"description": "d", "json-merge": maps}
			WithoutPlugin(got, tc.tool)
			if !reflect.DeepEqual(got, wantTyped) {
				t.Errorf("[]map[string]any: got %v, want %v", got, wantTyped)
			}
		})
	}
}

func decode(t *testing.T, s string, v any) {
	t.Helper()
	if err := json.Unmarshal([]byte(s), v); err != nil {
		t.Fatal(err)
	}
}
