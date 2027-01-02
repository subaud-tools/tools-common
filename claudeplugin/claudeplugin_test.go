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

func strconvQuote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// recorder is a testing.TB that keeps what AssertCurrent reports.
type recorder struct {
	testing.TB
	errs []string
}

func (r *recorder) Helper()                      {}
func (r *recorder) Name() string                 { return "TestPluginIsCurrent" }
func (r *recorder) Errorf(f string, args ...any) { r.errs = append(r.errs, fmt.Sprintf(f, args...)) }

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
