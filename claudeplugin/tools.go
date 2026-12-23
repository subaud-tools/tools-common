package claudeplugin

import (
	"fmt"
	"io/fs"
	"testing/fstest"
)

// Tools is every family tool that has a plugin: the one list both the
// published plugins and each tool's own release render from. creel has no
// page and no events, so its plugin has no mod (NoMod).
func Tools() []Spec {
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
