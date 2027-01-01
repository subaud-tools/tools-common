package pageserve

import (
	"net/url"
	"os"
	"strings"

	tools "github.com/subaud-tools/tools-common"
	"github.com/subaud-tools/tools-common/localweb"
)

// Place is where a hosted machine's page sits, as GET /api/kit/guide answers
// it beside the guide: the workspace, billet's start page for it, and the
// tools of the bar's switch and the workspace's launcher. The kit's bar draws
// it as the workspace link, the ⌂ to the launcher and the switch. On a
// person's own machine (localweb.OwnMachine) Machine is true, Workspace is the
// machine's name, Home is empty and the launcher is the machine's home page.
// Any other device has none.
type Place struct {
	Workspace string      `json:"workspace"`
	Home      string      `json:"home"`
	Tools     []PlaceTool `json:"tools"`
	Launcher  *Launcher   `json:"launcher,omitempty"`
	Machine   bool        `json:"machine,omitempty"`
}

// Launcher is the workspace's own page, https://<ws>.<domain>/, or a person's
// own machine's home page, which lists its tools. Current is set only by the
// launcher's own page (billet), never by a tool's guide.
type Launcher struct {
	Href    string `json:"href"`
	Current bool   `json:"current,omitempty"`
}

// PlaceTool is one tool of the switch: its name, its page on the machine, and
// whether it is the page's own tool.
type PlaceTool struct {
	Name    string `json:"name"`
	Href    string `json:"href"`
	Current bool   `json:"current,omitempty"`
}

// DefaultSwitch is the switch of a hosted page with no list (a
// PAGE_PUBLIC_TOOLS list that gives no names), in the order the bar draws
// them; cast's split page uses it too. Their addresses come from
// localweb.PublicOrigin, as every tool's own public address does.
var DefaultSwitch = []string{"diazo", tools.CastName, "galley"}

// place is the machine's place for a page of tool (the serve's Live.Tool),
// from PAGE_PUBLIC_DOMAIN (<ws>.<domain>): nil when it is unset or holds no
// workspace before a domain. Its switch is the PAGE_PUBLIC_TOOLS list when it
// gives any names, else DefaultSwitch. It has the launcher only when
// PAGE_PUBLIC_TOOLS is set, even to a file not written yet: billet sets it
// once the workspace's own address is the launcher, and before that the
// address forwards to cast. With PAGE_PUBLIC_DOMAIN unset it is the place of a
// person's own machine, or nil.
func place(tool string) *Place {
	if m, ok := localweb.OwnMachine(); ok {
		return machinePlace(m, tool)
	}
	full := localweb.PublicDomain()
	ws, domain, ok := strings.Cut(full, ".")
	if !ok {
		return nil
	}
	p := &Place{
		Workspace: ws,
		Home:      "https://" + domain + "/?w=" + url.QueryEscape(ws),
	}
	if strings.TrimSpace(os.Getenv(localweb.PublicToolsEnv)) != "" {
		p.Launcher = &Launcher{Href: "https://" + full + "/"}
	}
	names := localweb.PublicTools()
	if len(names) == 0 {
		names = DefaultSwitch
	}
	for _, name := range names {
		p.Tools = append(p.Tools, PlaceTool{Name: name, Href: localweb.PublicOrigin(name) + "/", Current: name == tool})
	}
	return p
}

// machinePlace is a person's own machine's place for a page of tool: its tools
// in its file's order, less the hidden ones that aren't tool, and no billet
// home, so nothing listens for billet's asks.
func machinePlace(m localweb.Machine, tool string) *Place {
	p := &Place{Workspace: m.Name, Launcher: &Launcher{Href: m.Home + "/"}, Machine: true}
	for _, t := range m.Tools {
		if t.Hidden && t.Name != tool {
			continue
		}
		p.Tools = append(p.Tools, PlaceTool{Name: t.Name, Href: t.Origin + "/", Current: t.Name == tool})
	}
	return p
}
