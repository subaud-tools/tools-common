package claudeplugin

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/subaud-tools/tools-common/channelmcp"
)

var galley = Spec{
	Name:        "galley",
	DisplayName: "galley",
	Bin:         "galley",
	ServerName:  "galley",
	Description: "Review documents in the browser; rounds land in the session that wrote them.",
	Author:      "Court Schuett",
	AuthorURL:   "https://galley.tools",
	Homepage:    "https://galley.tools",
	Repository:  "https://github.com/subaud-tools/galley",
	License:     "BUSL-1.1",
	Keywords:    []string{"review", "markdown"},
}

func TestRenderPluginManifest(t *testing.T) {
	files, err := Render(galley)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(files[".claude-plugin/plugin.json"], &m); err != nil {
		t.Fatal(err)
	}
	if m["name"] != "galley" || m["mcpServers"] != "./.mcp.json" || m["license"] != "BUSL-1.1" ||
		m["homepage"] != "https://galley.tools" || m["repository"] != "https://github.com/subaud-tools/galley" {
		t.Fatalf("plugin.json: %v", m)
	}
	if a, _ := m["author"].(map[string]any); a["name"] != "Court Schuett" || a["url"] != "https://galley.tools" {
		t.Fatalf("author: %v", m["author"])
	}
	if _, ok := m["version"]; ok {
		t.Fatal("plugin.json must not pin a version: Claude Code then versions the plugin by commit")
	}
}

func TestRenderMCPServerRunsChannel(t *testing.T) {
	s := galley
	s.ServerName, s.Bin = "casebook", "tackle-casebook"
	files, err := Render(s)
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		MCPServers map[string]struct {
			Command string   `json:"command"`
			Args    []string `json:"args"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(files[".mcp.json"], &m); err != nil {
		t.Fatal(err)
	}
	srv, ok := m.MCPServers["casebook"]
	if !ok || srv.Command != "tackle-casebook" || len(srv.Args) != 1 || srv.Args[0] != "channel" {
		t.Fatalf(".mcp.json: %s", files[".mcp.json"])
	}
}

func TestRenderHooksModule(t *testing.T) {
	s := galley
	s.Name, s.Bin = "my\"tool", "bin/with'quote"
	files, err := Render(s)
	if err != nil {
		t.Fatal(err)
	}
	var h struct {
		Modules []string `json:"modules"`
	}
	if err := json.Unmarshal(files["hooks/hooks.json"], &h); err != nil || len(h.Modules) != 1 || h.Modules[0] != "./register.js" {
		t.Fatalf("hooks.json: %s (%v)", files["hooks/hooks.json"], err)
	}
	js := string(files["hooks/register.js"])
	for _, want := range []string{`const NAME = "my\"tool"`, `const BIN = "bin/with'quote"`, `'watch'`, "CLAUDE_CODE_SESSION_ID", "turn.complete"} {
		if !strings.Contains(js, want) {
			t.Fatalf("register.js lacks %q", want)
		}
	}
	if strings.Contains(js, "{{") {
		t.Fatal("register.js has an unfilled template marker")
	}
	if node, err := exec.LookPath("node"); err == nil {
		cmd := exec.Command(node, "--check", "--input-type=module")
		cmd.Stdin = strings.NewReader(js)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("register.js is not valid JavaScript: %v\n%s", err, out)
		}
	}
}

// modRun is what a mod did under runMod's fake mods API.
type modRun struct {
	Submitted []string `json:"submitted"`
	Spawns    int      `json:"spawns"`
	// Watches is each watch's argv.
	Watches  [][]string `json:"watches"`
	Restarts int        `json:"restarts"`
	// Beats is how many 5-minute beats were scheduled on $.clock.after.
	Beats int `json:"beats"`
	// Reports is each `BIN report ...` the mod ran, with its env, apart from
	// `report activity` and `report waiting`, which go to Activity and
	// Waiting.
	Reports []struct {
		Argv []string          `json:"argv"`
		Env  map[string]string `json:"env"`
	} `json:"reports"`
	Logs []string `json:"logs"`
	// Said is each log the person sees in the conversation: those not sent to
	// the debug log.
	Said []string `json:"said"`
	// Order is "start <event>" and "end <event>" for each report but
	// activity, as they happened.
	Order []string `json:"order"`
	// Activity is the word of each `BIN report activity <word>`, in order.
	Activity []string `json:"activity"`
	// Waiting is the words after `BIN report waiting` of each such report,
	// space-joined, in order.
	Waiting []string `json:"waiting"`
}

// modOpts shapes runMod's fake Claude Code.
type modOpts struct {
	// Submit is the JavaScript value $.prompt.submit resolves with; "" is {}.
	Submit string
	// TurnComplete runs the turn.complete hook once the events are submitted.
	TurnComplete bool
	// ReportCode is the exit code of every `BIN report` the mod runs.
	ReportCode int
	// ReportMs is how long each `BIN report` takes to exit.
	ReportMs int
	// SubmitMs is how long $.prompt.submit takes to resolve: a submit made
	// mid-turn stays pending until the running turn completes.
	SubmitMs int
	// Events is JavaScript run after session.start has settled and before
	// TurnComplete: it calls hooks with fire(name, e), and fire('agent.spawn',
	// e, {agentId}) has next resolve with the given result. running() makes a
	// tool call's next, which resolves on end(); waitTick() runs the first
	// 5-second timer the mod set, and now is what $.clock.now answers (ms).
	// restart() starts watch again as its timer would.
	Events string
	// WatchEnd is the JavaScript value each watch's result resolves with; ""
	// is {code: 0}.
	WatchEnd string
	// WatchMs is how long each watch runs on the mod's clock.
	WatchMs int
	// Cut, when set, has each watch print out in two pieces, cut there.
	Cut int
}

// runMod runs a rendered register.js under node with a fake mods API: each
// spawned watch prints out on stdout, then exits 0. It reports every
// submitted prompt, how many times watch was spawned and how many restarts
// were scheduled on $.clock.after (a 300000 ms beat is kept for tick() and
// counted in Beats, not as a restart). A $.clock.after callback due in under 2 s
// (shorter than any restart delay) runs on a real timer, and the harness waits
// for it and for every submit before turn.complete and before it reports; a
// restart is counted and not run. $.env.get finds nothing (plain Claude Code),
// which the 0.17.0 mod asks.
func runMod(t *testing.T, js []byte, out string) modRun {
	t.Helper()
	return runModWith(t, js, out, modOpts{})
}

func runModWith(t *testing.T, js []byte, out string, o modOpts) modRun {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not on PATH")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "register.mjs"), js, 0o644); err != nil {
		t.Fatal(err)
	}
	submit := o.Submit
	if submit == "" {
		submit = "{}"
	}
	watchEnd := o.WatchEnd
	if watchEnd == "" {
		watchEnd = "{ code: 0 }"
	}
	harness := `
import { register } from './register.mjs'
const hooks = {}
register((name, fn) => { hooks[name] = fn })
const out = ` + strconvQuote(out) + `
const run = { submitted: [], watches: [], spawns: 0, restarts: 0, beats: 0, reports: [], logs: [], said: [], order: [], activity: [], waiting: [] }
let now = Date.parse('2026-12-13T21:36:00Z')
const waitFns = []
const waitTick = async () => { await settle(); const fn = waitFns.shift(); if (fn) await fn(); await settle() }
const running = () => { let end; const p = new Promise(r => { end = r }); return { next: async ev => { await p; return { result: {} } }, end } }
const waits = []
const restartFns = []
const restart = async () => { const fn = restartFns.shift(); if (fn) await fn(); await settle() }
const beatFns = []
const tick = async () => { const fn = beatFns.shift(); if (fn) await fn(); await settle() }
const cut = s => { const at = ` + strconv.Itoa(o.Cut) + `; return at ? [s.slice(0, at), s.slice(at)] : [s] }
const sleep = ms => new Promise(r => setTimeout(r, ms))
async function settle() {
  await sleep(200)
  for (let n = 0; n < waits.length; n = waits.length) await Promise.all(waits)
  await sleep(200)
}
const $ = {
  session: { id: async () => 'sid' },
  env: { get: async () => '' },
  process: { spawn: ({ argv, env }) => {
    const at = argv.indexOf('report')
    if (at > 0 && argv[at + 1] === 'activity') {
      run.activity.push(argv[at + 2])
      const result = Promise.resolve({ code: 0 })
      return { result, return() {}, async *[Symbol.asyncIterator]() {} }
    }
    if (at > 0 && argv[at + 1] === 'waiting') {
      run.waiting.push(argv.slice(at + 2).join(' '))
      const result = Promise.resolve({ code: 0 })
      return { result, return() {}, async *[Symbol.asyncIterator]() {} }
    }
    if (at > 0) {
      run.reports.push({ argv, env })
      const what = argv[at + 1]
      run.order.push('start ' + what)
      const result = new Promise(r => setTimeout(() => { run.order.push('end ' + what); r({ code: ` + strconv.Itoa(o.ReportCode) + ` }) }, ` + strconv.Itoa(o.ReportMs) + `))
      return { result, return() {}, async *[Symbol.asyncIterator]() { await result } }
    }
    run.spawns++
    run.watches.push(argv)
    return { result: Promise.resolve(` + watchEnd + `), return() {}, async *[Symbol.asyncIterator]() { for (const text of cut(out)) yield { stream: 'stdout', text }; now += ` + strconv.Itoa(o.WatchMs) + ` } }
  } },
  prompt: { submit: ({ text }) => {
    run.submitted.push(text)
    const p = sleep(` + strconv.Itoa(o.SubmitMs) + `).then(() => (` + submit + `))
    waits.push(p)
    return p
  } },
  ui: { log(text, o) { run.logs.push(text); if (o?.to !== 'debug') run.said.push(text) } },
  clock: { now: async () => now, after(ms, fn) {
    if (ms === 5000) {
      waitFns.push(fn)
      return
    }
    if (ms === 300000) {
      run.beats++
      beatFns.push(fn)
      return
    }
    if (ms >= 2000) {
      run.restarts++
      restartFns.push(fn)
      return
    }
    waits.push(sleep(ms).then(fn))
  } },
}
const fire = (name, e, result) => hooks[name]($, e, async ev => result ?? ev)
await hooks['session.start']($, {}, async e => e)
await settle()
` + o.Events + `
await settle()
if (` + strconv.FormatBool(o.TurnComplete) + `) {
  await hooks['turn.complete']($, {}, async e => e)
  await settle()
}
console.log(JSON.stringify(run))
`
	if err := os.WriteFile(filepath.Join(dir, "run.mjs"), []byte(harness), 0o644); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd := exec.Command(node, filepath.Join(dir, "run.mjs"))
	cmd.Stderr = &stderr
	b, err := cmd.Output()
	if err != nil {
		t.Fatalf("node: %v\n%s", err, stderr.String())
	}
	var r modRun
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatalf("node printed %q: %v", b, err)
	}
	return r
}

// TestModSubmitsTextVerbatim: the mod formats nothing; watch's text is the
// prompt, word for word.
func TestModSubmitsTextVerbatim(t *testing.T) {
	files, err := Render(galley)
	if err != nil {
		t.Fatal(err)
	}
	line := `{"text":"whatever  the binary\nsays","content":"c","meta":{"k":"v"}}` + "\n"
	r := runMod(t, files["hooks/register.js"], line)
	if len(r.Submitted) != 1 || r.Submitted[0] != "whatever  the binary\nsays" {
		t.Fatalf("submitted %q", r.Submitted)
	}
}

// TestAMessageClaudeCodePutsOffGoesAgain: messages that come together, one
// of them in two pieces, are each submitted whole; those Claude Code puts off,
// as its session was stopped, go again once a turn completes and are then
// reported landed; and a watch that ends is started again, or the session
// would hear nothing more.
func TestAMessageClaudeCodePutsOffGoesAgain(t *testing.T) {
	files, err := Render(galley)
	if err != nil {
		t.Fatal(err)
	}
	lines := `{"text":"one","report":"t1"}` + "\n" + `{"text":"two","report":"t2"}` + "\n"
	r := runModWith(t, files["hooks/register.js"], lines, modOpts{
		Cut:          len(lines) - 10,
		Submit:       `run.submitted.length <= 2 ? { drop: 'the session was stopped and nobody has sent input since' } : {}`,
		TurnComplete: true,
	})
	if want := []string{"one", "two", "one", "two"}; !slices.Equal(r.Submitted, want) {
		t.Fatalf("submitted %q, want %q: each put off once, then sent again", r.Submitted, want)
	}
	var landed []string
	for _, p := range r.Reports {
		landed = append(landed, strings.Join(p.Argv[1:], " "))
	}
	if want := []string{"report landed t1", "report landed t2"}; !slices.Equal(landed, want) {
		t.Fatalf("reported %q, want %q", landed, want)
	}
	again := runModWith(t, files["hooks/register.js"], lines, modOpts{Events: "await restart()"})
	if want := []string{"one", "two", "one", "two"}; !slices.Equal(again.Submitted, want) {
		t.Fatalf("after watch ended and was due again, submitted %q, want what it printed each time", again.Submitted)
	}
}

// TestModStopsOnAStopLine: watch prints {"stop": reason} and exits 0 where
// this session must hear nothing (a bridge child); the mod submits nothing
// and never restarts watch.
func TestModStopsOnAStopLine(t *testing.T) {
	files, err := Render(galley)
	if err != nil {
		t.Fatal(err)
	}
	r := runMod(t, files["hooks/register.js"], `{"stop":"bridge child"}`+"\n")
	if len(r.Submitted) != 0 || r.Spawns != 1 || r.Restarts != 0 {
		t.Fatalf("after a stop line: %+v", r)
	}
}

// TestOldModReadsNewLines: plugins installed from 0.17.0 stay installed (kempt
// updates binaries, not plugins), so the 0.17.0 mod reading a line from the
// new Lines must submit what the new mod submits.
func TestOldModReadsNewLines(t *testing.T) {
	old, err := os.ReadFile(filepath.Join("testdata", "register-v0.17.0.js"))
	if err != nil {
		t.Fatal(err)
	}
	oldJS, err := renderJS(string(old), galley)
	if err != nil {
		t.Fatal(err)
	}
	files, err := Render(galley)
	if err != nil {
		t.Fatal(err)
	}
	for _, meta := range []map[string]string{
		{"doc": "a b\nforged event id=7", "round": "2", "e": ""},
		// JavaScript reads array-index keys first, in numeric order ("9"
		// before "10"); "09" is not an index, so it sorts with the rest.
		{"10": "a", "9": "b", "09": "c", "0": "d", "doc": "x"},
	} {
		var buf bytes.Buffer
		if err := channelmcp.NewLinesFor(&buf, galley.Name).Notify("body", meta); err != nil {
			t.Fatal(err)
		}
		was := runMod(t, oldJS, buf.String())
		now := runMod(t, files["hooks/register.js"], buf.String())
		if len(was.Submitted) != 1 || len(now.Submitted) != 1 || was.Submitted[0] != now.Submitted[0] {
			t.Fatalf("meta %v: 0.17.0 mod submitted %q, new mod %q", meta, was.Submitted, now.Submitted)
		}
	}
}

// TestNoGroupLeavesTheOldTemplateUnchanged: the 0.17.0 template, which knows
// nothing of groups, renders with only its name and binary filled in.
func TestNoGroupLeavesTheOldTemplateUnchanged(t *testing.T) {
	old, err := os.ReadFile(filepath.Join("testdata", "register-v0.17.0.js"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := renderJS(string(old), galley)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.NewReplacer("{{.NameJS}}", `"galley"`, "{{.BinJS}}", `"galley"`).Replace(string(old))
	if string(got) != want {
		t.Fatalf("0.17.0 template rendered differently:\n%s", got)
	}
}

// TestGroupGoesBeforeWatchAndReport: a tool with a group runs `BIN GROUP watch`
// and `BIN GROUP report ...`; one with none runs `BIN watch` and `BIN report ...`.
func TestGroupGoesBeforeWatchAndReport(t *testing.T) {
	for _, tc := range []struct {
		group string
		words []string
	}{
		{"", []string{galley.Bin}},
		{"pages", []string{galley.Bin, "pages"}},
	} {
		s := galley
		s.Group = tc.group
		files, err := Render(s)
		if err != nil {
			t.Fatal(err)
		}
		r := runModWith(t, files["hooks/register.js"], `{"text":"hi","report":"t7"}`+"\n", modOpts{TurnComplete: true})
		watch := append(slices.Clone(tc.words), "watch")
		if len(r.Watches) != 1 || !slices.Equal(r.Watches[0], watch) {
			t.Fatalf("group %q: watches %q, want %q", tc.group, r.Watches, watch)
		}
		landed := append(slices.Clone(tc.words), "report", "landed", "t7")
		ended := append(slices.Clone(tc.words), "report", "turn-ended")
		if len(r.Reports) != 2 || !slices.Equal(r.Reports[0].Argv, landed) || !slices.Equal(r.Reports[1].Argv, ended) {
			t.Fatalf("group %q: reports %+v, want %q then %q", tc.group, r.Reports, landed, ended)
		}
	}
}

// TestGroupChangesOnlyTheTwoArgvsAndTheLogs: taking the group's word out of a
// grouped mod gives the ungrouped mod, byte for byte: it appears in the two
// argvs and in the five log lines that name the command.
func TestGroupChangesOnlyTheTwoArgvsAndTheLogs(t *testing.T) {
	plain, err := Render(galley)
	if err != nil {
		t.Fatal(err)
	}
	s := galley
	s.Group = "pages"
	grouped, err := Render(s)
	if err != nil {
		t.Fatal(err)
	}
	js := string(grouped["hooks/register.js"])
	if n := strings.Count(js, `"pages", `); n != 2 {
		t.Fatalf("the group appears %d times, want 2", n)
	}
	if n := strings.Count(js, `" pages" + `); n != 5 {
		t.Fatalf("the group appears in %d log lines, want 5", n)
	}
	stripped := strings.ReplaceAll(strings.ReplaceAll(js, `"pages", `, ""), `" pages" + `, "")
	if stripped != string(plain["hooks/register.js"]) {
		t.Fatal("the group changed more of register.js than its two argvs and its logs")
	}
	for p, b := range plain {
		if p != "hooks/register.js" && !bytes.Equal(b, grouped[p]) {
			t.Fatalf("the group changed %s", p)
		}
	}
}

func strconvQuote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func TestRenderRefusesIncompleteSpec(t *testing.T) {
	for _, s := range []Spec{{Bin: "b", ServerName: "s"}, {Name: "n", ServerName: "s"}, {Name: "n", Bin: "b"}, {NoServer: true}} {
		if _, err := Render(s); err == nil {
			t.Fatalf("want an error for %+v", s)
		}
	}
}

// recorder is a testing.TB that keeps what AssertCurrent reports.
type recorder struct {
	testing.TB
	errs []string
}

func (r *recorder) Helper()                      {}
func (r *recorder) Name() string                 { return "TestPluginIsCurrent" }
func (r *recorder) Errorf(f string, args ...any) { r.errs = append(r.errs, fmt.Sprintf(f, args...)) }

func TestAssertCurrentPassesOnAFreshRender(t *testing.T) {
	t.Setenv(UpdateEnv, "")
	dir := t.TempDir()
	if err := Write(dir, galley); err != nil {
		t.Fatal(err)
	}
	r := &recorder{TB: t}
	AssertCurrent(r, dir, galley)
	if len(r.errs) != 0 {
		t.Fatalf("fresh render reported drift: %v", r.errs)
	}
}

func TestAssertCurrentCatchesDrift(t *testing.T) {
	t.Setenv(UpdateEnv, "")
	dir := t.TempDir()
	if err := Write(dir, galley); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "hooks", "register.js"), []byte("// edited by hand\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, ".mcp.json")); err != nil {
		t.Fatal(err)
	}
	r := &recorder{TB: t}
	AssertCurrent(r, dir, galley)
	all := strings.Join(r.errs, "\n")
	for _, want := range []string{"hooks/register.js", ".mcp.json", UpdateEnv + "=1 go test -run '^TestPluginIsCurrent$'"} {
		if !strings.Contains(all, want) {
			t.Fatalf("drift report lacks %q:\n%s", want, all)
		}
	}
	if len(r.errs) != 2 {
		t.Fatalf("%d reports for two files that differ:\n%s", len(r.errs), all)
	}
	// A plugin that has no mod any more: Claude Code would still load one left
	// behind, which takes the messages too.
	s := galley
	s.NoMod = true
	r = &recorder{TB: t}
	AssertCurrent(r, dir, s)
	if all := strings.Join(r.errs, "\n"); !strings.Contains(all, "hooks directory") {
		t.Fatalf("a mod left behind was not reported:\n%s", all)
	}
}

func TestAssertCurrentRegeneratesWhenAsked(t *testing.T) {
	t.Setenv(UpdateEnv, "1")
	dir := t.TempDir()
	r := &recorder{TB: t}
	AssertCurrent(r, dir, galley)
	if len(r.errs) != 0 {
		t.Fatalf("update mode reported: %v", r.errs)
	}
	t.Setenv(UpdateEnv, "")
	AssertCurrent(r, dir, galley)
	if len(r.errs) != 0 {
		t.Fatalf("after update, still drift: %v", r.errs)
	}
}

// TestModReportsLandedWhenItsPromptStarts: submit resolving without a drop is
// the moment the event's turn starts; the mod hands the line's report token
// back unchanged with `BIN report landed`, in this session.
func TestModReportsLandedWhenItsPromptStarts(t *testing.T) {
	files, err := Render(galley)
	if err != nil {
		t.Fatal(err)
	}
	r := runModWith(t, files["hooks/register.js"], `{"text":"hi","report":"t7"}`+"\n", modOpts{})
	if len(r.Reports) != 1 || strings.Join(r.Reports[0].Argv, " ") != galley.Bin+" report landed t7" || r.Reports[0].Env["CLAUDE_CODE_SESSION_ID"] != "sid" {
		t.Fatalf("reports %+v", r.Reports)
	}
}

// TestModReportsNoLandedForADroppedPromptOrNoToken: a dropped prompt never
// landed, and a line with no token (a tool not on the lifecycle) reports
// nothing.
func TestModReportsNoLandedForADroppedPromptOrNoToken(t *testing.T) {
	files, err := Render(galley)
	if err != nil {
		t.Fatal(err)
	}
	dropped := runModWith(t, files["hooks/register.js"], `{"text":"hi","report":"t7"}`+"\n",
		modOpts{Submit: `{ drop: 'the prompt was removed from the queue before it ran' }`})
	plain := runModWith(t, files["hooks/register.js"], `{"text":"hi"}`+"\n", modOpts{})
	if len(dropped.Reports) != 0 || len(plain.Reports) != 0 {
		t.Fatalf("dropped %+v, no token %+v", dropped.Reports, plain.Reports)
	}
}

// TestModReportsTurnEndedOnTurnComplete: a turn.complete after one of this
// mod's events landed runs `BIN report turn-ended` in this session; the server
// works out what it ends.
func TestModReportsTurnEndedOnTurnComplete(t *testing.T) {
	files, err := Render(galley)
	if err != nil {
		t.Fatal(err)
	}
	r := runModWith(t, files["hooks/register.js"], `{"text":"hi","report":"t7"}`+"\n", modOpts{TurnComplete: true})
	if len(r.Reports) != 2 || strings.Join(r.Reports[1].Argv, " ") != galley.Bin+" report turn-ended" || r.Reports[1].Env["CLAUDE_CODE_SESSION_ID"] != "sid" {
		t.Fatalf("reports %+v", r.Reports)
	}
}

// TestModReportsOneAtATime: each report is its own process making its own
// call to the tool's server, so the mod runs them one after another; a
// turn-ended that overtook its turn's landed would end the wrong messages.
func TestModReportsOneAtATime(t *testing.T) {
	files, err := Render(galley)
	if err != nil {
		t.Fatal(err)
	}
	r := runModWith(t, files["hooks/register.js"], `{"text":"hi","report":"t7"}`+"\n", modOpts{TurnComplete: true, ReportMs: 300})
	want := []string{"start landed", "end landed", "start turn-ended"}
	if len(r.Order) < 3 || !slices.Equal(r.Order[:3], want) {
		t.Fatalf("order %q, want it to start with %q", r.Order, want)
	}
}

// TestModReportsNoTurnEndedWhenNothingLanded: a turn in which none of this
// mod's events landed runs nothing, so seven family plugins don't start seven
// binaries at the end of every turn.
func TestModReportsNoTurnEndedWhenNothingLanded(t *testing.T) {
	files, err := Render(galley)
	if err != nil {
		t.Fatal(err)
	}
	r := runModWith(t, files["hooks/register.js"], `{"text":"hi"}`+"\n", modOpts{TurnComplete: true})
	if len(r.Reports) != 0 {
		t.Fatalf("reports %+v", r.Reports)
	}
}

// TestModLogsAFailedReportOnce: a report that fails is logged and not run
// again; the pill stays at its last state.
func TestModLogsAFailedReportOnce(t *testing.T) {
	files, err := Render(galley)
	if err != nil {
		t.Fatal(err)
	}
	r := runModWith(t, files["hooks/register.js"], `{"text":"hi","report":"t7"}`+"\n", modOpts{ReportCode: 1})
	if len(r.Reports) != 1 {
		t.Fatalf("a failed report ran %d times", len(r.Reports))
	}
	if !slices.ContainsFunc(r.Logs, func(l string) bool { return strings.Contains(l, "report landed") && strings.Contains(l, "code 1") }) {
		t.Fatalf("no log of the failed report: %q", r.Logs)
	}
}

// TestModReportsHeldWhileTheSubmitIsPending: a submit still pending after a
// second means the agent is mid-turn; the mod runs `BIN report held` before
// that line's landed, and turn-ended after both.
func TestModReportsHeldWhileTheSubmitIsPending(t *testing.T) {
	files, err := Render(galley)
	if err != nil {
		t.Fatal(err)
	}
	r := runModWith(t, files["hooks/register.js"], `{"text":"hi","report":"t7"}`+"\n", modOpts{SubmitMs: 1500, TurnComplete: true})
	want := []string{galley.Bin + " report held t7", galley.Bin + " report landed t7", galley.Bin + " report turn-ended"}
	var got []string
	for _, rep := range r.Reports {
		got = append(got, strings.Join(rep.Argv, " "))
		if rep.Env["CLAUDE_CODE_SESSION_ID"] != "sid" {
			t.Fatalf("report %q ran without the session: %+v", rep.Argv, rep.Env)
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("reports %q, want %q", got, want)
	}
}

// TestModReportsNoHeldForAPromptThatStartsAtOnce: an idle session's submit
// resolves at once, so only landed runs; and a line with no token (a tool not
// on the lifecycle) reports nothing however long its submit waits.
func TestModReportsNoHeldForAPromptThatStartsAtOnce(t *testing.T) {
	files, err := Render(galley)
	if err != nil {
		t.Fatal(err)
	}
	fast := runModWith(t, files["hooks/register.js"], `{"text":"hi","report":"t7"}`+"\n", modOpts{})
	if len(fast.Reports) != 1 || strings.Join(fast.Reports[0].Argv, " ") != galley.Bin+" report landed t7" {
		t.Fatalf("an idle session's prompt reported %+v", fast.Reports)
	}
	plain := runModWith(t, files["hooks/register.js"], `{"text":"hi"}`+"\n", modOpts{SubmitMs: 1500})
	if len(plain.Reports) != 0 {
		t.Fatalf("a line with no token reported %+v", plain.Reports)
	}
}

// activityRun runs a mod that watches nothing through events and reports the
// activity words it ran.
func activityRun(t *testing.T, events string, o modOpts) modRun {
	t.Helper()
	files, err := Render(galley)
	if err != nil {
		t.Fatal(err)
	}
	o.Events = events
	return runModWith(t, files["hooks/register.js"], "", o)
}

// TestModReportsIdleAtSessionStart: the session's state goes to the server
// once when the mod starts, so a restarted serve learns it.
func TestModReportsIdleAtSessionStart(t *testing.T) {
	r := activityRun(t, "", modOpts{})
	if !slices.Equal(r.Activity, []string{"idle"}) {
		t.Fatalf("activity %q, want [idle]", r.Activity)
	}
}

// TestModReportsWorkingForATurn: turn.start makes the session working and the
// main loop's turn.complete idle; a second turn.start while working reports
// nothing new.
func TestModReportsWorkingForATurn(t *testing.T) {
	r := activityRun(t, `
await fire('turn.start', { turnId: 't1', text: 'hi' })
await fire('turn.start', { turnId: 't1', text: '' })
`, modOpts{TurnComplete: true})
	if want := []string{"idle", "working", "idle"}; !slices.Equal(r.Activity, want) {
		t.Fatalf("activity %q, want %q", r.Activity, want)
	}
}

// TestModStaysWorkingWhileASubagentRuns: a subagent started in a turn keeps
// the session working after the turn ends, until its own turn.complete
// (carrying its agentId); a subagent that ends reports no turn-ended.
func TestModStaysWorkingWhileASubagentRuns(t *testing.T) {
	r := activityRun(t, `
await fire('turn.start', { turnId: 't1', text: 'hi' })
await fire('agent.spawn', { prompt: 'p' }, { model: 'm', agentId: 'a1' })
await fire('agent.spawn', { prompt: 'p' }, { deny: 'no' })
await fire('turn.complete', { turnId: 't1' })
await fire('turn.complete', { turnId: 't2', agentId: 'a1' })
`, modOpts{})
	if want := []string{"idle", "working", "idle"}; !slices.Equal(r.Activity, want) {
		t.Fatalf("activity %q, want %q", r.Activity, want)
	}
}

// TestModReportsWorkingForASubagentAlone: a subagent a plugin starts while no
// turn runs makes the session working until it ends.
func TestModReportsWorkingForASubagentAlone(t *testing.T) {
	r := activityRun(t, `
await fire('agent.spawn', { prompt: 'p' }, { model: 'm', agentId: 'a1' })
await fire('agent.spawn', { prompt: 'p' }, { model: 'm', agentId: 'a2' })
await fire('turn.complete', { turnId: 'x', agentId: 'a1' })
await fire('turn.complete', { turnId: 'y', agentId: 'a2' })
`, modOpts{})
	if want := []string{"idle", "working", "idle"}; !slices.Equal(r.Activity, want) {
		t.Fatalf("activity %q, want %q", r.Activity, want)
	}
}

// TestModReportsNoTurnEndedForASubagentsTurn: a line landed, then a
// subagent's run ends: that is not the main turn ending.
func TestModReportsNoTurnEndedForASubagentsTurn(t *testing.T) {
	files, err := Render(galley)
	if err != nil {
		t.Fatal(err)
	}
	r := runModWith(t, files["hooks/register.js"], `{"text":"hi","report":"t7"}`+"\n", modOpts{Events: `
await fire('turn.complete', { turnId: 'x', agentId: 'a1' })
`})
	if len(r.Reports) != 1 || strings.Join(r.Reports[0].Argv, " ") != galley.Bin+" report landed t7" {
		t.Fatalf("reports %+v", r.Reports)
	}
}

// TestAPluginWithItsModRendersAsItDid: testdata/galley-plugin is the galley
// spec's plugin as rendered before Spec had NoMod. A spec without NoMod must
// still render it byte for byte. After a deliberate change to the template,
// regenerate with CLAUDEPLUGIN_UPDATE=1 go test -run '^TestAPluginWithItsModRendersAsItDid$' ./claudeplugin/
func TestAPluginWithItsModRendersAsItDid(t *testing.T) {
	AssertCurrent(t, filepath.Join("testdata", "galley-plugin"), galley)
	files, err := Render(galley)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{".claude-plugin/plugin.json", ".mcp.json", "hooks/hooks.json", "hooks/register.js"}
	if got := files.paths(); !slices.Equal(got, want) {
		t.Fatalf("files: %v, want %v", got, want)
	}
}

// TestNoModRendersNoHooksFiles: a tool with no page and no events gets the
// manifest and the tool server, the same bytes as with a mod, and nothing
// under hooks/.
func TestNoModRendersNoHooksFiles(t *testing.T) {
	with, err := Render(galley)
	if err != nil {
		t.Fatal(err)
	}
	s := galley
	s.NoMod = true
	files, err := Render(s)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{".claude-plugin/plugin.json", ".mcp.json"}
	if got := files.paths(); !slices.Equal(got, want) {
		t.Fatalf("files: %v, want %v", got, want)
	}
	for _, p := range want {
		if !bytes.Equal(files[p], with[p]) {
			t.Errorf("%s differs from the same spec's with a mod:\n%s", p, files[p])
		}
	}
	dir := t.TempDir()
	if err := Write(dir, s); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "hooks")); !os.IsNotExist(err) {
		t.Fatalf("Write made a hooks directory: %v", err)
	}
}

// TestRenderSkillsOnly: a tool with skills and no server needs only a name,
// and gets a manifest that points at no .mcp.json, and nothing else.
func TestRenderSkillsOnly(t *testing.T) {
	files, err := Render(Spec{Name: "cast", NoServer: true})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := files.paths(), []string{".claude-plugin/plugin.json"}; !slices.Equal(got, want) {
		t.Fatalf("files: %v, want %v", got, want)
	}
	if got, want := string(files[".claude-plugin/plugin.json"]), "{\n  \"name\": \"cast\"\n}\n"; got != want {
		t.Fatalf("plugin.json = %s, want %s", got, want)
	}
}

// TestNoServerRefusesAServerName: the two contradict each other, and leaving
// the server out in silence would lose a tool its channel.
func TestNoServerRefusesAServerName(t *testing.T) {
	s := galley
	s.NoServer = true
	if _, err := Render(s); err == nil || !strings.Contains(err.Error(), "NoServer") {
		t.Fatalf("got %v", err)
	}
}

// TestAssertCurrentCatchesAModLeftInANoModPlugin: a hooks directory in a
// committed NoMod plugin would load as a mod, so it is drift.
func TestAssertCurrentCatchesAModLeftInANoModPlugin(t *testing.T) {
	t.Setenv(UpdateEnv, "")
	dir := t.TempDir()
	if err := Write(dir, galley); err != nil {
		t.Fatal(err)
	}
	s := galley
	s.NoMod = true
	r := &recorder{TB: t}
	AssertCurrent(r, dir, s)
	if all := strings.Join(r.errs, "\n"); !strings.Contains(all, "hooks") {
		t.Fatalf("a hooks directory in a NoMod plugin was not reported: %q", all)
	}
	if err := os.RemoveAll(filepath.Join(dir, "hooks")); err != nil {
		t.Fatal(err)
	}
	r = &recorder{TB: t}
	AssertCurrent(r, dir, s)
	if len(r.errs) != 0 {
		t.Fatalf("a NoMod plugin with no hooks directory reported drift: %v", r.errs)
	}
}

// TestModHasABeatEvery5Minutes: the mod names the interval it re-reports on.
func TestModHasABeatEvery5Minutes(t *testing.T) {
	files, err := Render(galley)
	if err != nil {
		t.Fatal(err)
	}
	if js := string(files["hooks/register.js"]); !strings.Contains(js, "BEAT_EVERY = 300000") {
		t.Fatal("register.js lacks BEAT_EVERY = 300000")
	}
}

// TestModReportsWorkingAgainOnEachBeat: while a turn runs, each beat reports
// working again, and the next is scheduled; the one restart is the watch's.
func TestModReportsWorkingAgainOnEachBeat(t *testing.T) {
	r := activityRun(t, `
await fire('turn.start', { turnId: 't1', text: 'hi' })
await tick()
await tick()
`, modOpts{})
	if want := []string{"idle", "working", "working", "working"}; !slices.Equal(r.Activity, want) {
		t.Fatalf("activity %q, want %q", r.Activity, want)
	}
	if r.Beats != 3 || r.Restarts != 1 {
		t.Fatalf("beats %d restarts %d, want 3 and 1 (the watch's own restart)", r.Beats, r.Restarts)
	}
}

// TestModBeatEndsWithTheWork: a beat due after the turn completed reports
// nothing and schedules nothing; a turn that starts again beats on its own
// chain, and the old chain's beat does not double it.
func TestModBeatEndsWithTheWork(t *testing.T) {
	r := activityRun(t, `
await fire('turn.start', { turnId: 't1', text: 'hi' })
await fire('turn.complete', { turnId: 't1' })
await tick()
`, modOpts{})
	if want := []string{"idle", "working", "idle"}; !slices.Equal(r.Activity, want) {
		t.Fatalf("activity %q, want %q", r.Activity, want)
	}
	if r.Beats != 1 {
		t.Fatalf("beats %d, want 1", r.Beats)
	}
	r = activityRun(t, `
await fire('turn.start', { turnId: 't1', text: 'hi' })
await fire('turn.complete', { turnId: 't1' })
await fire('turn.start', { turnId: 't2', text: 'hi' })
await tick()
await tick()
`, modOpts{})
	if want := []string{"idle", "working", "idle", "working", "working"}; !slices.Equal(r.Activity, want) {
		t.Fatalf("activity %q, want %q", r.Activity, want)
	}
}

// TestModBeatContinuesForASubagentAfterTheTurn: a subagent keeps the beat
// going after its turn ends, and its end stops it.
func TestModBeatContinuesForASubagentAfterTheTurn(t *testing.T) {
	r := activityRun(t, `
await fire('turn.start', { turnId: 't1', text: 'hi' })
await fire('agent.spawn', { prompt: 'p' }, { model: 'm', agentId: 'a1' })
await fire('turn.complete', { turnId: 't1' })
await tick()
await fire('turn.complete', { turnId: 'x', agentId: 'a1' })
await tick()
`, modOpts{})
	if want := []string{"idle", "working", "working", "idle"}; !slices.Equal(r.Activity, want) {
		t.Fatalf("activity %q, want %q", r.Activity, want)
	}
}

// TestModReportsNoWaitingAtSessionStart: the mod says once, as it starts,
// that the session waits on nothing, so a restarted serve learns it.
func TestModReportsNoWaitingAtSessionStart(t *testing.T) {
	r := activityRun(t, "", modOpts{})
	if !slices.Equal(r.Waiting, []string{"none"}) {
		t.Fatalf("waiting %q, want [none]", r.Waiting)
	}
}

// TestModReportsAToolThatRunsAWhile: a tool call still running 5 seconds after
// it started is reported by its name and start, never its arguments; its end
// clears it.
func TestModReportsAToolThatRunsAWhile(t *testing.T) {
	r := activityRun(t, `
const call = running()
const done = hooks['tool.call']($, { tool: 'request_secret', name: 'SECRET_NAME' }, call.next)
await waitTick()
call.end()
await done
`, modOpts{})
	want := []string{"none", "tool request_secret 2026-12-13T21:36:00.000Z", "none"}
	if !slices.Equal(r.Waiting, want) {
		t.Fatalf("waiting %q, want %q", r.Waiting, want)
	}
}

// TestModReportsNoQuickTool: a tool call that ends before 5 seconds reports
// nothing.
func TestModReportsNoQuickTool(t *testing.T) {
	r := activityRun(t, `
await fire('tool.call', { tool: 'Bash', command: 'ls' }, { result: {} })
await waitTick()
`, modOpts{})
	if !slices.Equal(r.Waiting, []string{"none"}) {
		t.Fatalf("waiting %q, want [none]", r.Waiting)
	}
}

// TestModReportsTheEarliestToolStillRunning: with calls in parallel, the one
// that started first is reported until it ends, then the next.
func TestModReportsTheEarliestToolStillRunning(t *testing.T) {
	r := activityRun(t, `
const a = running(), b = running()
const da = hooks['tool.call']($, { tool: 'A' }, a.next)
now += 1000
const db = hooks['tool.call']($, { tool: 'B' }, b.next)
await waitTick()
await waitTick()
a.end()
await da
b.end()
await db
`, modOpts{})
	want := []string{"none", "tool A 2026-12-13T21:36:00.000Z", "tool B 2026-12-13T21:36:01.000Z", "none"}
	if !slices.Equal(r.Waiting, want) {
		t.Fatalf("waiting %q, want %q", r.Waiting, want)
	}
}

// A session that is stopped or resumed hangs watch up while Claude Code still
// runs for a moment. What the mod says then stays in the conversation, above
// everything the person reads after Resume.
func TestModSaysNothingWhenWatchIsHungUp(t *testing.T) {
	files, err := Render(galley)
	if err != nil {
		t.Fatal(err)
	}
	r := runModWith(t, files["hooks/register.js"], "", modOpts{WatchEnd: "{ code: null, signal: 'SIGHUP' }"})
	if len(r.Said) != 0 || r.Restarts != 1 {
		t.Fatalf("said %q, restarts %d; want nothing said and one restart", r.Said, r.Restarts)
	}
}

// Only a watch that keeps ending is said, once, until it has run again.
func TestModSaysOnceThatWatchKeepsEnding(t *testing.T) {
	files, err := Render(galley)
	if err != nil {
		t.Fatal(err)
	}
	many := strings.Repeat("await restart()\n", 8)
	r := runModWith(t, files["hooks/register.js"], "", modOpts{WatchEnd: "{ code: 1 }", Events: many})
	if want := []string{"galley channel failed: exit code 1"}; !slices.Equal(r.Said, want) || r.Spawns != 9 {
		t.Fatalf("said %q in %d watches, want %q in 9", r.Said, r.Spawns, want)
	}
	r = runModWith(t, files["hooks/register.js"], "", modOpts{WatchEnd: "{ code: 1 }", WatchMs: 60000, Events: many})
	if len(r.Said) != 0 {
		t.Fatalf("said %q of watches that each ran a minute", r.Said)
	}
}
