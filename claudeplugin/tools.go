package claudeplugin

import (
	"fmt"
	"io/fs"
	"testing/fstest"
)

// Tools is every family tool that has a plugin: the one list both the
// published plugins and each tool's own release render from. It is Published,
// then cast and billet, which have skills and no server (NoServer): their
// plugins come only with their releases.
func Tools() []Spec {
	return append(Published(),
		Spec{
			Name:        "cast",
			DisplayName: "cast",
			Bin:         "cast",
			NoServer:    true,
			Description: "Pick, start and return to agent sessions in tmux; the skills help an agent choose a family tool, lay out its page and show you around.",
			Author:      "Court Schuett",
			AuthorURL:   "https://tackle.tools",
			Homepage:    "https://tackle.tools",
			Keywords:    []string{"agents", "sessions", "tmux"},
		},
		Spec{
			Name:        "billet",
			DisplayName: "billet",
			Bin:         "billet",
			NoServer:    true,
			Description: "Workspaces in your own AWS account that you reach from a browser or a phone; the skill sets billet up and runs them.",
			Author:      "Court Schuett",
			AuthorURL:   "https://billet.tools",
			Homepage:    "https://billet.tools",
			Keywords:    []string{"workspaces", "aws", "remote"},
		},
	)
}

// Published is the plugins the subaud-tools marketplace (subaud-tools/plugins)
// holds, in its order. creel has no page and no events, so its plugin has no
// mod (NoMod).
func Published() []Spec {
	return []Spec{
		{
			Name:        "diazo",
			DisplayName: "diazo",
			Bin:         "diazo",
			ServerName:  "diazo",
			Description: "Plan with an agent on a page in the browser; what you decide there lands in the session that opened the folder.",
			Author:      "Court Schuett",
			Homepage:    "https://diazo.tools",
			Repository:  "https://github.com/subaud-tools/plugins",
			License:     "MIT",
			Keywords:    []string{"planning", "design", "spec"},
		},
		{
			Name:        "muster",
			DisplayName: "muster",
			Bin:         "muster",
			ServerName:  "muster-channel",
			Description: "Mail on the muster bus starts a turn in the session it was sent to.",
			Author:      "Court Schuett",
			AuthorURL:   "https://muster.tools",
			Homepage:    "https://muster.tools",
			Repository:  "https://github.com/subaud-tools/plugins",
			License:     "MIT",
			Keywords:    []string{"agents", "coordination", "tmux", "messaging"},
		},
		{
			Name:        "galley",
			DisplayName: "galley",
			Bin:         "galley",
			ServerName:  "galley",
			Description: "Review documents in the browser; rounds land in the session that wrote them.",
			Author:      "Court Schuett",
			AuthorURL:   "https://galley.tools",
			Homepage:    "https://galley.tools",
			Repository:  "https://github.com/subaud-tools/plugins",
			License:     "MIT",
			Keywords:    []string{"review", "markdown", "writing", "editing"},
		},
		{
			Name:        "cull",
			DisplayName: "cull",
			Bin:         "cull",
			ServerName:  "cull",
			Description: "Judge your tests with Jev; Court's answers from cull's review page land in the session that asked.",
			Author:      "Court Schuett",
			AuthorURL:   "https://tackle.tools",
			Homepage:    "https://tackle.tools",
			Repository:  "https://github.com/subaud-tools/plugins",
			License:     "MIT",
			Keywords:    []string{"tests", "testing", "review"},
		},
		{
			Name:        "imprint",
			DisplayName: "imprint",
			Bin:         "imprint",
			ServerName:  "imprint",
			Description: "npm publishing, trusted publishers and deprecation, one step at a time; each step's progress lands in the session that started it.",
			Author:      "Court Schuett",
			AuthorURL:   "https://tackle.tools",
			Homepage:    "https://tackle.tools",
			Repository:  "https://github.com/subaud-tools/plugins",
			License:     "MIT",
			Keywords:    []string{"npm", "publishing", "trusted-publishing"},
		},
		{
			Name:        "sift",
			DisplayName: "sift",
			Bin:         "sift",
			ServerName:  "sift",
			Description: "Audit agent instruction files; the user's decisions from sift's review page land in the session that asked.",
			Author:      "Court Schuett",
			AuthorURL:   "https://tackle.tools",
			Homepage:    "https://tackle.tools",
			Repository:  "https://github.com/subaud-tools/plugins",
			License:     "MIT",
			Keywords:    []string{"instructions", "agents", "review"},
		},
		{
			Name:        "casebook",
			DisplayName: "casebook",
			Bin:         "casebook",
			ServerName:  "casebook",
			Description: "Decide the fate of every repo, pull request, issue, branch and worktree; the user's messages from casebook's page land in the session.",
			Author:      "Court Schuett",
			AuthorURL:   "https://casebook.tools",
			Homepage:    "https://casebook.tools",
			Repository:  "https://github.com/subaud-tools/plugins",
			License:     "MIT",
			Keywords:    []string{"github", "triage", "branches", "worktrees"},
		},
		{
			Name:        "kempt",
			DisplayName: "kempt",
			Bin:         "kempt",
			ServerName:  "kempt",
			Description: "Keep this machine matching its layers from kempt's page; when you ask an agent about a failed step, a Doctor finding or a lint error, it lands in the session.",
			Author:      "Court Schuett",
			AuthorURL:   "https://kempt.tools",
			Homepage:    "https://kempt.tools",
			Repository:  "https://github.com/subaud-tools/plugins",
			License:     "MIT",
			Keywords:    []string{"dotfiles", "setup", "layers", "packages"},
		},
		{
			Name:        "muda",
			DisplayName: "muda",
			Bin:         "muda",
			ServerName:  "muda",
			Description: "Find and fix delivery waste with evidence; the user's answers from muda's page land in the session that owns the project.",
			Author:      "Court Schuett",
			AuthorURL:   "https://muda.tools",
			Homepage:    "https://muda.tools",
			Repository:  "https://github.com/subaud-tools/plugins",
			License:     "MIT",
			Keywords:    []string{"ci", "delivery", "waste", "review"},
		},
		{
			Name:        "creel",
			DisplayName: "creel",
			Bin:         "creel",
			ServerName:  "creel",
			NoMod:       true,
			Description: "The agent asks you for a secret by name in a masked popup; the value goes into the project's .env file without entering the conversation.",
			Author:      "Court Schuett",
			AuthorURL:   "https://tackle.tools",
			Homepage:    "https://tackle.tools",
			Repository:  "https://github.com/subaud-tools/plugins",
			License:     "MIT",
			Keywords:    []string{"secrets", "env", "tmux"},
		},
	}
}

// Tool is the Spec in Tools with this name, and whether there is one.
func Tool(name string) (Spec, bool) {
	for _, s := range Tools() {
		if s.Name == name {
			return s, true
		}
	}
	return Spec{}, false
}

// ToolPlugin is the plugin a tool's release carries: the one Render gives for
// its Spec in Tools, plus each skill's files at skills/<name>/. skills maps a
// skill's name to its files, by path relative to the skill's folder.
func ToolPlugin(name string, skills map[string]map[string][]byte) (fs.FS, error) {
	s, ok := Tool(name)
	if !ok {
		return nil, fmt.Errorf("claudeplugin: %s is not in Tools", name)
	}
	files, err := Render(s)
	if err != nil {
		return nil, err
	}
	plugin := fstest.MapFS{}
	for p, body := range files {
		plugin[p] = &fstest.MapFile{Data: body, Mode: 0o644}
	}
	for skill, files := range skills {
		for p, body := range files {
			plugin["skills/"+skill+"/"+p] = &fstest.MapFile{Data: body, Mode: 0o644}
		}
	}
	return plugin, nil
}

// WithoutPlugin takes out of a setup package what the tool's plugin brings,
// for a release whose setup is derived from a declaration that installs
// without kempt also use. pkg is the decoded package, changed in place. From
// the merge of each json-merge entry go the subaud-tools marketplace, the
// tool's published plugin and its server in pi's channelServers. An entry
// left with no merge, remove or remove-hooks goes, and so does a list left
// with no entries. Everything else stays, and the list keeps the type its
// decoder gave it: []any or []map[string]any.
func WithoutPlugin(pkg map[string]any, tool string) {
	switch entries := pkg["json-merge"].(type) {
	case []any:
		setEntries(pkg, withoutPlugin(entries, tool))
	case []map[string]any:
		setEntries(pkg, withoutPlugin(entries, tool))
	}
}

// setEntries leaves the key out when there are none: an encoder would write
// an empty list.
func setEntries[E any](pkg map[string]any, entries []E) {
	if len(entries) == 0 {
		delete(pkg, "json-merge")
		return
	}
	pkg["json-merge"] = entries
}

// withoutPlugin is the entries that still do something once each has lost
// what the plugin brings.
func withoutPlugin[E any](entries []E, tool string) []E {
	s, _ := Tool(tool)
	var kept []E
	for _, e := range entries {
		entry, _ := any(e).(map[string]any)
		merge, ok := entry["merge"].(map[string]any)
		if !ok {
			kept = append(kept, e)
			continue
		}
		dropKey(merge, "extraKnownMarketplaces", "subaud-tools")
		dropKey(merge, "enabledPlugins", tool+"@subaud-tools")
		dropKey(merge, "channelServers", s.ServerName)
		if len(merge) == 0 {
			delete(entry, "merge")
			if entry["remove"] == nil && entry["remove-hooks"] == nil {
				continue
			}
		}
		kept = append(kept, e)
	}
	return kept
}

// dropKey deletes key from the table merge has at parent, and the table too
// when that empties it.
func dropKey(merge map[string]any, parent, key string) {
	table, _ := merge[parent].(map[string]any)
	if _, ok := table[key]; !ok {
		return
	}
	delete(table, key)
	if len(table) == 0 {
		delete(merge, parent)
	}
}
