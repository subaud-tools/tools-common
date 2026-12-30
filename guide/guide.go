// Package guide holds the family guide's text, embedded in every binary that
// builds on tools-common: one section per tool (tools/<name>.md), how the
// tools fit together (fit.md), what the words a person would look up mean
// (words.md) and the getting-started walks (walks/<tool>.md, walk.go). The
// Guide tab, the walk and the agent's map all read it from here rather than
// restating it.
//
// Every ask in it is something the user says to their agent; no text tells
// the user to type a family command. load refuses content that breaks a rule,
// naming the file and the part.
package guide

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"

	tools "github.com/subaud-tools/tools-common"
)

//go:embed fit.md words.md tools/*.md
var content embed.FS

// Family is every family tool a guide text may name, by command name, in the
// order the guide lists them.
var Family = []string{"diazo", "galley", "muda", tools.CastName, "scratch", "creel", "muster", "kempt", "casebook", "sift", "cull", "imprint", "billet"}

// Tool is one tool's section. Core tools have every part; light ones have
// a summary, When and one ask, and may leave the rest empty.
type Tool struct {
	Name     string   // command name, the file's name
	Summary  string   // what it is, in one sentence
	Core     bool     // a full section (weight: core) or a short entry (weight: light)
	Extra    bool     // extra: true, not installed with the family; kempt adopts it on the person's yes
	Beta     bool     // beta: true, it works but is still changing; the kit badges it
	Asks     []string // things to say to the agent
	When     string   // markdown: when to reach for it
	Skip     string   // markdown: when to skip it
	Where    string   // markdown: where it sits in the flow
	Pointers string   // markdown: pointers from real use
}

type set struct {
	tools []Tool
	fit   string
	words string
}

var loaded = sync.OnceValues(func() (set, error) { return load(content) })

// Tools returns every tool's section, core first, each group in Family order.
func Tools() ([]Tool, error) {
	s, err := loaded()
	return s.tools, err
}

// Fit returns how the tools fit together, as markdown.
func Fit() string {
	s, _ := loaded()
	return s.fit
}

// Words returns what the words a person would look up mean, as markdown. The
// full list, for whoever builds the pages, is PAGE-WORDS.md.
func Words() string {
	s, _ := loaded()
	return s.words
}

// Named returns the family tools text names, by whole word (diazo_open names
// diazo; kempts names nothing), in Family order.
func Named(text string) []string {
	var out []string
	for _, name := range Family {
		if wordRe(name).MatchString(text) {
			out = append(out, name)
		}
	}
	return out
}

func wordRe(name string) *regexp.Regexp {
	return regexp.MustCompile(`(^|[^A-Za-z0-9-])` + regexp.QuoteMeta(name) + `([^A-Za-z0-9-]|$)`)
}

func load(fsys fs.FS) (set, error) {
	var s set
	var errs []error
	fit, err := fs.ReadFile(fsys, "fit.md")
	if err != nil {
		return s, err
	}
	s.fit = string(fit)
	errs = append(errs, commands("fit.md", s.fit)...)
	errs = append(errs, placeholders("fit.md", s.fit, false)...)
	words, err := fs.ReadFile(fsys, "words.md")
	if err != nil {
		return s, err
	}
	s.words = string(words)
	errs = append(errs, commands("words.md", s.words)...)
	errs = append(errs, placeholders("words.md", s.words, false)...)

	names, err := fs.Glob(fsys, "tools/*.md")
	if err != nil {
		return s, err
	}
	for _, f := range names {
		b, err := fs.ReadFile(fsys, f)
		if err != nil {
			return s, err
		}
		t, terrs := parseTool(f, string(b))
		errs = append(errs, terrs...)
		s.tools = append(s.tools, t)
	}
	rank := func(t Tool) int {
		r := slices.Index(Family, t.Name)
		if !t.Core {
			r += len(Family)
		}
		return r
	}
	slices.SortFunc(s.tools, func(a, b Tool) int { return rank(a) - rank(b) })

	return s, errors.Join(errs...)
}

// commands finds lines that tell the user to type a family command: a line in
// a fenced block, a line after a "$ " prompt, or a line opening with an inline
// code span, whose first word is a family tool.
func commands(file, text string) []error {
	var errs []error
	fenced := false
	for i, line := range strings.Split(text, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "```") {
			fenced = !fenced
			continue
		}
		t = strings.TrimLeft(t, "-*+> ")
		code := fenced
		if r, ok := strings.CutPrefix(t, "$ "); ok {
			t, code = r, true
		}
		if r, ok := strings.CutPrefix(t, "`"); ok {
			t, code = r, true
		}
		if !code {
			continue
		}
		first := strings.FieldsFunc(t, func(r rune) bool { return r == ' ' || r == '`' })
		if len(first) > 0 && slices.Contains(Family, first[0]) {
			errs = append(errs, fmt.Errorf("%s:%d: a family command for the user to type: %q", file, i+1, strings.TrimSpace(line)))
		}
	}
	return errs
}

var (
	placeholderRe = regexp.MustCompile(`<[A-Za-z][^<>\n]*>`)
	inlineCodeRe  = regexp.MustCompile("`[^`\n]*`")
)

// placeholders finds placeholders written <like this> outside code: markdown
// parsers (galley's, the Guide tab's) take them for raw HTML and drop them, so
// guide text writes them ‹like this›. Inline code spans are skipped, and so
// are fenced blocks unless fences holds asks, which are shown as text.
func placeholders(file, text string, fences bool) []error {
	var errs []error
	fenced := false
	for i, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fenced = !fenced
			continue
		}
		if fenced && !fences {
			continue
		}
		if m := placeholderRe.FindString(inlineCodeRe.ReplaceAllString(line, "")); m != "" {
			errs = append(errs, fmt.Errorf("%s:%d: placeholder %s: write it ‹%s›", file, i+1, m, m[1:len(m)-1]))
		}
	}
	return errs
}

// frontMatter splits "---\n<front>\n---\n<body>" into its key: value pairs,
// list items gathered under the key above them, and the body.
func frontMatter(text string) (map[string][]string, string, bool) {
	rest, ok := strings.CutPrefix(text, "---\n")
	if !ok {
		return nil, text, false
	}
	front, body, ok := strings.Cut(rest, "\n---\n")
	if !ok {
		return nil, text, false
	}
	m := map[string][]string{}
	key := ""
	for _, line := range strings.Split(front, "\n") {
		if item, ok := strings.CutPrefix(strings.TrimSpace(line), "- "); ok && key != "" {
			m[key] = append(m[key], strings.TrimSpace(item))
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(k)
		if v = strings.TrimSpace(v); v != "" {
			m[key] = append(m[key], v)
		} else if _, seen := m[key]; !seen {
			m[key] = nil
		}
	}
	return m, body, true
}

// sections splits a body on its "## " headings.
func sections(body string) map[string]string {
	m := map[string]string{}
	head := ""
	var b strings.Builder
	flush := func() {
		if head != "" {
			m[head] = strings.TrimSpace(b.String())
		}
		b.Reset()
	}
	for _, line := range strings.Split(body, "\n") {
		if h, ok := strings.CutPrefix(line, "## "); ok {
			flush()
			head = strings.TrimSpace(h)
			continue
		}
		b.WriteString(line + "\n")
	}
	flush()
	return m
}

func parseTool(file, text string) (Tool, []error) {
	var errs []error
	bad := func(format string, a ...any) {
		errs = append(errs, fmt.Errorf("%s: "+format, append([]any{file}, a...)...))
	}
	t := Tool{Name: strings.TrimSuffix(path.Base(file), ".md")}
	front, body, ok := frontMatter(text)
	if !ok {
		bad("no front matter")
		return t, errs
	}
	one := func(k string) string {
		if v := front[k]; len(v) == 1 {
			return v[0]
		}
		bad("front matter needs one %s", k)
		return ""
	}
	if n := one("name"); n != "" && n != t.Name {
		bad("name %s is not the file's name", n)
	}
	if !slices.Contains(Family, t.Name) {
		bad("%s is not a family tool", t.Name)
	}
	t.Summary = one("summary")
	errs = append(errs, placeholders(file+" summary", t.Summary, true)...)
	switch w := one("weight"); w {
	case "core":
		t.Core = true
	case "light", "":
	default:
		bad("weight is core or light, not %s", w)
	}
	switch b := front["beta"]; {
	case b == nil:
	case len(b) == 1 && b[0] == "true":
		t.Beta = true
	case len(b) == 1 && b[0] == "false":
	default:
		bad("beta is true or false, not %s", strings.Join(b, " "))
	}
	switch x := front["extra"]; {
	case x == nil:
	case len(x) == 1 && x[0] == "true":
		t.Extra = true
	case len(x) == 1 && x[0] == "false":
	default:
		bad("extra is true or false, not %s", strings.Join(x, " "))
	}
	t.Asks = front["asks"]
	if t.Core {
		if len(t.Asks) < 2 {
			bad("a core tool has at least 2 asks, not %d", len(t.Asks))
		}
	} else if len(t.Asks) < 1 {
		bad("needs at least one of asks")
	}
	for _, a := range t.Asks {
		errs = append(errs, commands(file+" asks", "```\n"+a+"\n```")...)
		errs = append(errs, placeholders(file+" asks", a, true)...)
	}
	sec := sections(body)
	t.When, t.Skip, t.Where, t.Pointers = sec["When to reach for it"], sec["When to skip it"], sec["Where it sits"], sec["Pointers"]
	need := []struct{ head, got string }{{"When to reach for it", t.When}}
	if t.Core {
		need = append(need, struct{ head, got string }{"When to skip it", t.Skip},
			struct{ head, got string }{"Where it sits", t.Where}, struct{ head, got string }{"Pointers", t.Pointers})
	}
	for _, n := range need {
		if n.got == "" {
			bad("missing ## %s", n.head)
		}
	}
	errs = append(errs, commands(file, body)...)
	errs = append(errs, placeholders(file, body, false)...)
	return t, errs
}
