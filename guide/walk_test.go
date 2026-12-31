package guide

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// The walks are cast's, diazo's, galley's and kempt's, in that order, each its
// clicks on hooks the tools put on their pages under these exact names, and
// each ending on a card that leads to the next walk (kempt's leads nowhere).
func TestWalksAreCastDiazoGalleyKempt(t *testing.T) {
	ws, err := Walks()
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		tool, next string
		targets    []string
	}{
		{"cast", "diazo", []string{"cast-tab", "sessions-tab", "folders-tab"}},
		{"diazo", "galley", []string{"reply", "direction", "choose", "approve-spec", "approve-plan"}},
		{"galley", "kempt", []string{"add-instruction", "revise", "approve", "share"}},
		{"kempt", "", []string{"section-update", "section-configured", "section-layers"}},
	}
	if len(ws) != len(want) {
		t.Fatalf("%d walks, want %d", len(ws), len(want))
	}
	placeholder := regexp.MustCompile(`<[A-Za-z][^>]*>`)
	for i, w := range ws {
		wt := want[i]
		if w.Tool != wt.tool {
			t.Fatalf("walk %d is %s, want %s", i+1, w.Tool, wt.tool)
		}
		if one, err := WalkFor(wt.tool); err != nil || one.Tool != wt.tool || len(one.Steps) != len(w.Steps) {
			t.Errorf("WalkFor(%s) = %s with %d steps, %v", wt.tool, one.Tool, len(one.Steps), err)
		}
		if len(w.Steps) != len(wt.targets) {
			t.Fatalf("%s: %d steps, want %d", w.Tool, len(w.Steps), len(wt.targets))
		}
		for j, s := range w.Steps {
			if s.N != j+1 || s.Of != len(wt.targets) || s.Tool != wt.tool || s.Target != wt.targets[j] {
				t.Errorf("%s step %d is %d of %d %s/%s, want %s/%s", w.Tool, j+1, s.N, s.Of, s.Tool, s.Target, wt.tool, wt.targets[j])
			}
			if s.Title == "" || (s.Note == "" && s.After == nil) || s.Look == "" || s.Agent == "" {
				t.Errorf("%s step %d: a part is empty: %+v", w.Tool, s.N, s)
			}
			if !strings.HasPrefix(s.Title, "Press ") && !strings.HasPrefix(s.Title, "Answer ") && !strings.HasPrefix(s.Title, "Select ") && !strings.HasPrefix(s.Title, "Read ") {
				t.Errorf("%s step %d: its title is not what to do: %q", w.Tool, s.N, s.Title)
			}
			text := s.Prepare + s.Title + s.Note
			if strings.ContainsAny(text, "`$") || placeholder.MatchString(text) {
				t.Errorf("%s step %d: a note holds something to type or a placeholder: %q", w.Tool, s.N, text)
			}
			if got := s.Selector(); got != `[data-walk="`+wt.targets[j]+`"]` {
				t.Errorf("%s step %d: selector %s", w.Tool, s.N, got)
			}
			if s.OK != (s.Press == "ok") {
				t.Errorf("%s step %d: ok %v but press %q", w.Tool, s.N, s.OK, s.Press)
			}
		}
		if w.End.Tool != wt.tool || len(w.End.Learned) == 0 || w.End.Next == "" || w.End.NextTool != wt.next {
			t.Errorf("%s: end card %+v, want next_tool %q", w.Tool, w.End, wt.next)
		}
	}
	cast, diazo, galley, kempt := ws[0].Steps, ws[1].Steps, ws[2].Steps, ws[3].Steps
	all := slices.Concat(cast, diazo, galley, kempt)
	// cast's first step (the right-hand side) is an OK note; every other step
	// is a click on the control.
	if !cast[0].OK || slices.ContainsFunc(all[1:], func(s WalkStep) bool { return s.OK }) {
		t.Error("only cast's first step carries an ok button")
	}
	// "Nothing to prepare." in the file is a step with nothing to prepare.
	if cast[1].Prepare != "" || diazo[0].Prepare == "" {
		t.Errorf("prepare lines: %q / %q", cast[1].Prepare, diazo[0].Prepare)
	}
	if cast[0].Title != "Press OK." || !strings.HasPrefix(cast[0].Note, "On the left you talk to your agent.") {
		t.Errorf("the note's first line is its title: %q / %q", cast[0].Title, cast[0].Note)
	}
	// A press that opens something the next card or step would cover is
	// followed by a second note: Sessions, since the next step opens cast's
	// left column over the list, Update, since the next note lies on it, and each part's last press but diazo's
	// Approve, which opens nothing.
	after := map[string]WalkAfter{
		"sessions-tab":   {Title: "Your work is here.", Note: "Each piece of work has its own session. It goes on when you close the window, and you find it again here."},
		"folders-tab":    {Title: "Your projects go here.", Note: "A project's folder is called a workspace. You can add yours after the walk."},
		"share":          {Title: "Pass it on.", Note: "Save it, or copy it to send to somebody."},
		"section-update": {Title: "New versions show here.", Note: "Nothing changes until you say so."},
		"section-layers": {Title: "Your changes get their own layer.", Note: "The suite's setup is the layer called starter. What you change goes on top of it, and an update keeps it."},
	}
	for _, s := range all {
		var got WalkAfter
		if s.After != nil {
			got = *s.After
		}
		if got != after[s.Target] {
			t.Errorf("%s: after note %+v, want %+v", s.Target, got, after[s.Target])
		}
		if s.Foot != (s.Tool == "diazo") {
			t.Errorf("%s/%s: foot %v; diazo's notes sit under the page, the others beside the control", s.Tool, s.Target, s.Foot)
		}
		// galley's step 2 waits while the learner writes, not the agent.
		writing := s.Target == "revise"
		if writing != (s.WaitRing == "add-words") {
			t.Errorf("%s: rings %q while it waits", s.Target, s.WaitRing)
		}
		if writing && s.Prepare != "Write what you'd change, then press Add instruction." {
			t.Errorf("galley's step 2 waits with %q", s.Prepare)
		}
		if !writing && s.Prepare != "" && !strings.HasSuffix(s.Prepare, " If it asks you something on the left, answer it there.") {
			t.Errorf("%s: its preparing note doesn't say where to answer: %q", s.Target, s.Prepare)
		}
		// A note has no scrollbar: spotlight.test.js draws notes this long and
		// holds them to the split page's half of a 1280 by 800 window.
		if n := len([]rune(s.Title + s.Note)); n > 180 || len([]rune(s.Prepare)) > 180 || len([]rune(got.Title+got.Note)) > 180 {
			t.Errorf("%s: a note is longer than 180 characters", s.Target)
		}
	}
	for _, w := range ws {
		if n := len([]rune(strings.Join(w.End.Learned, "") + w.End.Next)); n > 360 {
			t.Errorf("%s: its end card is %d characters, over 360", w.Tool, n)
		}
	}
	if slices.ContainsFunc(all, func(s WalkStep) bool { return strings.Contains(s.Agent, "scratch place") }) {
		t.Error("an agent line points at the scratch place; the plan folder and the practice README are separate paths (diazo writes its own README.md in a plan's folder)")
	}
	if !strings.Contains(diazo[0].Agent, "practice plan's folder") || !strings.Contains(galley[0].Agent, "practice README") {
		t.Errorf("diazo's and galley's first steps name the paths cast guide start prints: %q / %q", diazo[0].Agent, galley[0].Agent)
	}
	// galley's first control appears only once a passage is selected; the
	// editor being there is when the step is ready.
	if galley[0].Ready != "select-passage" || slices.ContainsFunc(slices.Concat(cast, diazo, galley[1:], kempt), func(s WalkStep) bool { return s.Ready != "" }) {
		t.Errorf("only galley's first step carries ready: %q", galley[0].Ready)
	}
	if b, _ := json.Marshal(galley[0]); !strings.Contains(string(b), `"ready":"select-passage"`) {
		t.Errorf("galley step 1 JSON has no ready: %s", b)
	}
	b, _ := json.Marshal(kempt[1])
	for _, k := range []string{"ready", "after", "foot", "wait_ring"} {
		if strings.Contains(string(b), `"`+k+`"`) {
			t.Errorf("a step with no %s has one in its JSON: %s", k, b)
		}
	}
	// The practice plan's check is read, never run, and the README is written
	// once, in galley's first step: a command would ask for permission.
	if !strings.Contains(diazo[4].Agent, `"**Checks:** Read README.md: it has ten lines and says what the repo is for."`) || !strings.Contains(diazo[4].Agent, "don't build it") {
		t.Errorf("diazo step 5's agent line: %q", diazo[4].Agent)
	}
	// diazo cites decisions only (and, in a spec, the agent's calls): the
	// spec's and plan's agent lines say to cite the tone decision, not DIRN.
	if !strings.Contains(diazo[3].Agent, `"Rests on: DCSN1"`) || !strings.Contains(diazo[4].Agent, `"**Serves:** DCSN1"`) {
		t.Errorf("diazo steps 4 and 5 say what to cite: %q / %q", diazo[3].Agent, diazo[4].Agent)
	}
	// diazo refuses a first plan before the Verify call, and an understanding
	// card would open in front of the decision step 3 lights.
	if !strings.Contains(diazo[3].Agent, "Verify call") || !strings.Contains(diazo[2].Agent, "no understanding") {
		t.Errorf("diazo steps 3 and 4 say what diazo needs of the agent: %q / %q", diazo[2].Agent, diazo[3].Agent)
	}
	if _, err := WalkFor("muster"); err == nil {
		t.Error("WalkFor(muster) found a walk")
	}
}

// Each walk opens on an intro card, in the approved words: what
// the tool is for and what the learner will do in it. Its button is the
// kit's Start.
func TestEachWalkOpensOnItsIntroCard(t *testing.T) {
	want := map[string]WalkIntro{
		"cast": {Tool: "cast", Title: "cast: your sessions.",
			Text: "A session is one piece of work, with your agent in it. cast keeps them all."},
		"diazo": {Tool: "diazo", Title: "diazo: decide before anything is built.",
			Text: "Your agent wants to write a small README, a page that says what a project is. You answer it, make a choice and approve the plan."},
		"galley": {Tool: "galley", Title: "galley: improve a text together.",
			Text: "Your agent writes the README. You mark what should change, and your agent rewrites it."},
		"kempt": {Tool: "kempt", Title: "kempt: what is on this device.",
			Text: "kempt set up everything you've seen so far, and keeps it up to date."},
	}
	ws, err := Walks()
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range ws {
		if w.Intro != want[w.Tool] {
			t.Errorf("%s's intro card:\n got %+v\nwant %+v", w.Tool, w.Intro, want[w.Tool])
		}
	}
	// diazo's and galley's end cards close on how to start the tool yourself:
	// a request to the agent, quoted, with ‹›-marked parts the learner fills.
	lastLearned := map[string]string{
		"diazo":  `For a change of your own, tell your agent: "Plan this with diazo: ‹your idea›."`,
		"galley": `For a text of your own, tell your agent: "Let's use galley to edit ‹file›."`,
	}
	for _, w := range ws {
		if want, ok := lastLearned[w.Tool]; ok && w.End.Learned[len(w.End.Learned)-1] != want {
			t.Errorf("%s's end card's last learned line is %q, want %q", w.Tool, w.End.Learned[len(w.End.Learned)-1], want)
		}
	}
	b, _ := json.Marshal(map[string]WalkIntro{"intro": ws[0].Intro})
	if !strings.HasPrefix(string(b), `{"intro":{"tool":"cast","title":"cast: your sessions.","text":"A session is`) {
		t.Errorf("intro card JSON: %s", b)
	}
}

// A step's JSON is the spotlight body interface.md names; the agent's line
// stays out of it.
func TestWalkStepJSONIsTheSpotlightBody(t *testing.T) {
	w, err := WalkFor("cast")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(w.Steps[0])
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	for _, k := range []string{"n", "of", "tool", "walk", "look", "prepare", "title", "note"} {
		if _, ok := m[k]; !ok {
			t.Errorf("step JSON has no %s: %s", k, b)
		}
	}
	if m["walk"] != "cast-tab" || m["agent"] != nil || m["target"] != nil {
		t.Errorf("step JSON: %s", b)
	}
	b, _ = json.Marshal(w.Steps[0])
	if !strings.Contains(string(b), `"press":"ok"`) || !strings.Contains(string(b), `"ok":true`) {
		t.Errorf("ok step JSON: %s", b)
	}
	b, _ = json.Marshal(w.Steps[2])
	if !strings.Contains(string(b), `"after":{"title":"Your projects go here.","note":"A project's`) {
		t.Errorf("after note JSON: %s", b)
	}
	d, _ := WalkFor("diazo")
	g, _ := WalkFor("galley")
	b, _ = json.Marshal([]WalkStep{d.Steps[0], g.Steps[1]})
	if !strings.Contains(string(b), `"foot":true`) || !strings.Contains(string(b), `"wait_ring":"add-words"`) {
		t.Errorf("foot and wait_ring JSON: %s", b)
	}
	b, _ = json.Marshal(w.End)
	for _, k := range []string{`"tool":"cast"`, `"learned":[`, `"next":"Next: plan`, `"next_tool":"diazo"`} {
		if !strings.Contains(string(b), k) {
			t.Errorf("end card JSON has no %s: %s", k, b)
		}
	}
}

func TestWalkValidationCatches(t *testing.T) {
	const end = "## end\nlearned: x\nnext: y\nnext_tool:\n"
	step := func(head, extra, note string) string {
		return head + "\ntool: diazo\ntarget: a\nlook: x\nagent: x\n" + extra + "\n\n" + note + "\n\n"
	}
	ok := "## intro\ntitle: T.\ntext: Why.\n\n" + step("## 1", "prepare: Nothing to prepare.", "Press a.\nWhy.")
	for name, tc := range map[string]struct{ body, want string }{
		"unknown tool":    {strings.Replace(ok, "diazo", "nope", 1) + end, "not a family tool"},
		"other tool":      {strings.Replace(ok, "diazo", "galley", 1) + end, "walk is diazo's"},
		"a command":       {step("## 1", "prepare: x", "Run `diazo open`.\nWhy.") + end, "to type"},
		"a placeholder":   {step("## 1", "prepare: x", "Press <button>.\nWhy.") + end, "placeholder"},
		"prep command":    {step("## 1", "prepare: Run $ x", "Press a.\nWhy.") + end, "to type"},
		"bad hook":        {strings.Replace(ok, "target: a", "target: A b", 1) + end, "hook"},
		"bad ready":       {step("## 1", "prepare: x\nready: Not A hook", "Press a.\nWhy.") + end, "ready"},
		"bad wait ring":   {step("## 1", "prepare: x\nwait_ring: Not A hook", "Press a.\nWhy.") + end, "wait_ring"},
		"bad foot":        {step("## 1", "prepare: x\nfoot: no", "Press a.\nWhy.") + end, "foot"},
		"half an after":   {step("## 1", "prepare: x\nafter: There.", "Press a.") + end, "after_note"},
		"after to type":   {step("## 1", "prepare: x\nafter: There.\nafter_note: Run `x`.", "Press a.") + end, "to type"},
		"no agent":        {strings.Replace(ok, "agent: x\n", "", 1) + end, "agent"},
		"no prepare":      {step("## 1", "", "Press a.\nWhy.") + end, "prepare"},
		"no note":         {step("## 1", "prepare: x", "Press a.") + end, "explanation"},
		"an advance":      {step("## 1", "prepare: x\nadvance: diazo: x", "Press a.\nWhy.") + end, "the click moves the walk on"},
		"out of order":    {"## intro\ntitle: T.\ntext: Why.\n\n" + step("## 2", "prepare: x", "Press a.\nWhy.") + end, "step 2"},
		"no end card":     {ok, "no end card"},
		"no intro":        {strings.Replace(ok, "## intro\ntitle: T.\ntext: Why.\n\n", "", 1) + end, "no intro card"},
		"intro no title":  {strings.Replace(ok, "title: T.\n", "", 1) + end, "intro card: no title"},
		"intro no text":   {strings.Replace(ok, "text: Why.\n", "", 1) + end, "intro card: no text"},
		"intro to type":   {strings.Replace(ok, "text: Why.", "text: Run `x`.", 1) + end, "intro card: holds something"},
		"intro after":     {step("## 1", "prepare: x", "Press a.\nWhy.") + "## intro\ntitle: T.\ntext: Why.\n\n" + end, "intro card comes after"},
		"nothing learned": {ok + "## end\nnext: y\nnext_tool:\n", "learned"},
		"no next":         {ok + "## end\nlearned: x\nnext_tool:\n", "next"},
		"bad next tool":   {ok + "## end\nlearned: x\nnext: y\nnext_tool: nope\n", "next_tool"},
		"step after end":  {ok + end + step("## 2", "prepare: x", "Press a.\nWhy."), "after the end card"},
	} {
		_, err := parseWalk(fstest.MapFS{"walks/diazo.md": {Data: []byte("# Walk\n\nIntro.\n\n" + tc.body)}}, "diazo")
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err %v, want %q", name, err, tc.want)
		}
	}
	if _, err := parseWalk(fstest.MapFS{"walks/diazo.md": {Data: []byte("# Walk\n\n" + ok + end)}}, "diazo"); err != nil {
		t.Errorf("a good walk: %v", err)
	}
}
