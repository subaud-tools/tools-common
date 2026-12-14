package channelmcp

import (
	"bytes"
	"encoding/json"
	"log"
	"os"
	"strings"
	"testing"
	"time"
)

type gotReport struct {
	Event ReportEvent
	Token string
}

// pingAfter sends a ping and waits for its answer: Run handles lines in
// order, so every report sent before it has been handled by then.
func pingAfter(t *testing.T, h Handler, lines ...string) {
	t.Helper()
	w, sc := drive(t, h)
	for _, l := range lines {
		send(t, w, l)
	}
	send(t, w, `{"jsonrpc":"2.0","id":99,"method":"ping"}`)
	if m := read(t, sc); m["id"] != float64(99) {
		t.Fatalf("a report was answered, or the ping was not: %v", m)
	}
}

func TestReportCallsOnReportForEachEvent(t *testing.T) {
	var got []gotReport
	h := Handler{Name: "m", Version: "1", OnReport: func(e ReportEvent, token string) {
		got = append(got, gotReport{e, token})
	}}
	pingAfter(t, h,
		`{"jsonrpc":"2.0","method":"notifications/channels/report","params":{"event":"held","report":"t7"}}`,
		`{"jsonrpc":"2.0","method":"notifications/channels/report","params":{"event":"landed","report":"t7"}}`,
		`{"jsonrpc":"2.0","method":"notifications/channels/report","params":{"event":"turn_ended","report":""}}`,
		`{"jsonrpc":"2.0","method":"notifications/channels/report","params":{"event":"turn_ended"}}`,
	)
	want := []gotReport{{ReportHeld, "t7"}, {ReportLanded, "t7"}, {ReportTurnEnded, ""}, {ReportTurnEnded, ""}}
	if len(got) != len(want) {
		t.Fatalf("OnReport calls = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("call %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestMalformedReportIsIgnoredAndLogged(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	var got []gotReport
	h := Handler{Name: "m", Version: "1", OnReport: func(e ReportEvent, token string) {
		got = append(got, gotReport{e, token})
	}}
	pingAfter(t, h,
		`{"jsonrpc":"2.0","method":"notifications/channels/report","params":{"event":"landed"}}`,
		`{"jsonrpc":"2.0","method":"notifications/channels/report","params":"landed t7"}`,
	)
	if len(got) != 0 {
		t.Errorf("a malformed report reached OnReport: %+v", got)
	}
	if n := strings.Count(logs.String(), "channelmcp: ignored report"); n != 2 {
		t.Errorf("want 2 logged ignores, got %d:\n%s", n, logs.String())
	}
}

// An event a newer harness sends that this tool doesn't know yet is dropped
// without a word: a log line would reach the harness's stderr on every turn.
func TestUnknownReportEventIsIgnoredSilently(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	var got []gotReport
	h := Handler{Name: "m", Version: "1", OnReport: func(e ReportEvent, token string) {
		got = append(got, gotReport{e, token})
	}}
	pingAfter(t, h,
		`{"jsonrpc":"2.0","method":"notifications/channels/report","params":{"event":"future_event","working":false}}`,
		`{"jsonrpc":"2.0","method":"notifications/channels/report","params":{"event":"future_event","report":"t7"}}`,
	)
	if len(got) != 0 {
		t.Errorf("an unknown event reached OnReport: %+v", got)
	}
	if logs.Len() != 0 {
		t.Errorf("an unknown event was logged:\n%s", logs.String())
	}
}

// activity names no event: its working flag reaches OnReport as the token
// "working" or "idle".
func TestReportCallsOnReportForActivity(t *testing.T) {
	var got []gotReport
	h := Handler{Name: "m", Version: "1", OnReport: func(e ReportEvent, token string) {
		got = append(got, gotReport{e, token})
	}}
	pingAfter(t, h,
		`{"jsonrpc":"2.0","method":"notifications/channels/report","params":{"event":"activity","working":true}}`,
		`{"jsonrpc":"2.0","method":"notifications/channels/report","params":{"event":"activity","working":false}}`,
	)
	want := []gotReport{{ReportActivity, ActivityWorking}, {ReportActivity, ActivityIdle}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("OnReport calls = %+v, want %+v", got, want)
	}
}

func TestMalformedActivityIsIgnoredAndLogged(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	var got []gotReport
	h := Handler{Name: "m", Version: "1", OnReport: func(e ReportEvent, token string) {
		got = append(got, gotReport{e, token})
	}}
	pingAfter(t, h,
		`{"jsonrpc":"2.0","method":"notifications/channels/report","params":{"event":"activity"}}`,
		`{"jsonrpc":"2.0","method":"notifications/channels/report","params":{"event":"activity","working":"yes"}}`,
		`{"jsonrpc":"2.0","method":"notifications/channels/report","params":{"event":"activity","working":null}}`,
		`{"jsonrpc":"2.0","method":"notifications/channels/report","params":{"event":"activity","report":"working"}}`,
	)
	if len(got) != 0 {
		t.Errorf("a malformed activity reached OnReport: %+v", got)
	}
	if n := strings.Count(logs.String(), "channelmcp: ignored report"); n != 4 {
		t.Errorf("want 4 logged ignores, got %d:\n%s", n, logs.String())
	}
}

// wakeups reaches OnReport with its fire times sorted, in UTC, comma-joined:
// the list as sent may be in any order, and an empty one is "".
func TestReportCallsOnReportForWakeups(t *testing.T) {
	var got []gotReport
	h := Handler{Name: "m", Version: "1", OnReport: func(e ReportEvent, token string) {
		got = append(got, gotReport{e, token})
	}}
	pingAfter(t, h,
		`{"jsonrpc":"2.0","method":"notifications/channels/report","params":{"event":"wakeups","wakeups":[{"fire_at":"2026-12-06T12:30:00+01:00","reason":"check CI"},{"fire_at":"2026-12-06T10:00:00.5Z"}]}}`,
		`{"jsonrpc":"2.0","method":"notifications/channels/report","params":{"event":"wakeups","wakeups":[]}}`,
	)
	want := []gotReport{
		{ReportWakeups, "2026-12-06T10:00:00.5Z,2026-12-06T11:30:00Z"},
		{ReportWakeups, ""},
	}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("OnReport calls = %+v, want %+v", got, want)
	}
}

func TestMalformedWakeupsIsIgnoredAndLogged(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	var got []gotReport
	h := Handler{Name: "m", Version: "1", OnReport: func(e ReportEvent, token string) {
		got = append(got, gotReport{e, token})
	}}
	pingAfter(t, h,
		`{"jsonrpc":"2.0","method":"notifications/channels/report","params":{"event":"wakeups"}}`,
		`{"jsonrpc":"2.0","method":"notifications/channels/report","params":{"event":"wakeups","wakeups":null}}`,
		`{"jsonrpc":"2.0","method":"notifications/channels/report","params":{"event":"wakeups","wakeups":[{"fire_at":"2026-12-06T10:00:00Z"},{"fire_at":"tomorrow"}]}}`,
		`{"jsonrpc":"2.0","method":"notifications/channels/report","params":{"event":"wakeups","wakeups":[{"reason":"no time"}]}}`,
	)
	if len(got) != 0 {
		t.Errorf("a malformed wakeups reached OnReport: %+v", got)
	}
	if n := strings.Count(logs.String(), "channelmcp: ignored report"); n != 4 {
		t.Errorf("want 4 logged ignores, got %d:\n%s", n, logs.String())
	}
}

func TestParseWakeupsReadsTheToken(t *testing.T) {
	var token string
	h := Handler{Name: "m", Version: "1", OnReport: func(_ ReportEvent, tok string) { token = tok }}
	pingAfter(t, h,
		`{"jsonrpc":"2.0","method":"notifications/channels/report","params":{"event":"wakeups","wakeups":[{"fire_at":"2026-12-06T12:30:00+01:00"},{"fire_at":"2026-12-06T10:00:00.5Z"}]}}`)
	times, err := ParseWakeups(token)
	if err != nil {
		t.Fatalf("ParseWakeups(%q): %v", token, err)
	}
	want := []time.Time{
		time.Date(2026, 12, 6, 10, 0, 0, 5e8, time.UTC),
		time.Date(2026, 12, 6, 11, 30, 0, 0, time.UTC),
	}
	if len(times) != 2 || !times[0].Equal(want[0]) || !times[1].Equal(want[1]) {
		t.Errorf("ParseWakeups(%q) = %v, want %v", token, times, want)
	}
	if times, err := ParseWakeups(""); times != nil || err != nil {
		t.Errorf(`ParseWakeups("") = %v, %v, want nil, nil`, times, err)
	}
	if _, err := ParseWakeups("2026-12-06T10:00:00Z,soon"); err == nil {
		t.Error("ParseWakeups took a token with a bad time")
	}
}

func TestReportWithNoHandlerIsIgnored(t *testing.T) {
	pingAfter(t, Handler{Name: "m", Version: "1"},
		`{"jsonrpc":"2.0","method":"notifications/channels/report","params":{"event":"landed","report":"t7"}}`)
}

func TestLinesCarryTheReportToken(t *testing.T) {
	var buf bytes.Buffer
	l := NewLinesFor(&buf, "diazo")
	if err := l.Notify("hi", map[string]string{MetaReport: "t7", "folder": "f"}); err != nil {
		t.Fatal(err)
	}
	if err := l.Notify("no token", map[string]string{"folder": "f"}); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n")
	var first, second map[string]any
	_ = json.Unmarshal([]byte(lines[0]), &first)
	_ = json.Unmarshal([]byte(lines[1]), &second)
	if first["report"] != "t7" {
		t.Errorf("watch line lacks the report token: %s", lines[0])
	}
	if _, ok := second["report"]; ok {
		t.Errorf("an event with no token must print no report field: %s", lines[1])
	}
}

// waiting reaches OnReport as one token, which ParseWaiting reads back: the
// tool a session is in and since when, the provider error its turn stopped
// on, or nothing (an empty waiting clears it).
func TestReportCallsOnReportForWaiting(t *testing.T) {
	var got []gotReport
	h := Handler{Name: "m", Version: "1", OnReport: func(e ReportEvent, token string) {
		got = append(got, gotReport{e, token})
	}}
	pingAfter(t, h,
		`{"jsonrpc":"2.0","method":"notifications/channels/report","params":{"event":"waiting","waiting":{"kind":"tool","name":"request_secret","since":"2026-12-13T22:36:00+01:00"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/channels/report","params":{"event":"waiting","waiting":{"kind":"provider-error","message":"usage limit reached","at":"2026-12-13T23:00:00Z"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/channels/report","params":{"event":"waiting","waiting":{}}}`,
	)
	if len(got) != 3 {
		t.Fatalf("OnReport calls = %+v, want 3", got)
	}
	want := []Waiting{
		{Kind: WaitingTool, Name: "request_secret", Since: time.Date(2026, 12, 13, 21, 36, 0, 0, time.UTC)},
		{Kind: WaitingProviderError, Message: "usage limit reached", Since: time.Date(2026, 12, 13, 23, 0, 0, 0, time.UTC)},
		{},
	}
	for i, g := range got {
		if g.Event != ReportWaiting {
			t.Errorf("call %d event %q, want waiting", i, g.Event)
		}
		w, err := ParseWaiting(g.Token)
		if err != nil {
			t.Fatalf("ParseWaiting(%q): %v", g.Token, err)
		}
		if w.Kind != want[i].Kind || w.Name != want[i].Name || w.Message != want[i].Message || !w.Since.Equal(want[i].Since) {
			t.Errorf("call %d = %+v, want %+v", i, w, want[i])
		}
	}
	if got[2].Token != "" {
		t.Errorf("a cleared waiting's token = %q, want empty", got[2].Token)
	}
}

// A provider's error can be long; what reaches the tool is cut to
// MaxWaitingText characters.
func TestWaitingMessageIsCut(t *testing.T) {
	var token string
	h := Handler{Name: "m", Version: "1", OnReport: func(_ ReportEvent, tok string) { token = tok }}
	long := strings.Repeat("é", MaxWaitingText+50)
	pingAfter(t, h,
		`{"jsonrpc":"2.0","method":"notifications/channels/report","params":{"event":"waiting","waiting":{"kind":"provider-error","message":"`+long+`","at":"2026-12-13T23:00:00Z"}}}`)
	w, err := ParseWaiting(token)
	if err != nil {
		t.Fatal(err)
	}
	if n := len([]rune(w.Message)); n != MaxWaitingText {
		t.Errorf("message has %d characters, want %d", n, MaxWaitingText)
	}
}

func TestMalformedWaitingIsIgnoredAndLogged(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	var got []gotReport
	h := Handler{Name: "m", Version: "1", OnReport: func(e ReportEvent, token string) {
		got = append(got, gotReport{e, token})
	}}
	pingAfter(t, h,
		`{"jsonrpc":"2.0","method":"notifications/channels/report","params":{"event":"waiting"}}`,
		`{"jsonrpc":"2.0","method":"notifications/channels/report","params":{"event":"waiting","waiting":{"kind":"tool","since":"2026-12-13T21:36:00Z"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/channels/report","params":{"event":"waiting","waiting":{"kind":"tool","name":"x","since":"soon"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/channels/report","params":{"event":"waiting","waiting":{"kind":"provider-error","message":"m"}}}`,
	)
	if len(got) != 0 {
		t.Errorf("a malformed waiting reached OnReport: %+v", got)
	}
	if n := strings.Count(logs.String(), "channelmcp: ignored report"); n != 4 {
		t.Errorf("want 4 logged ignores, got %d:\n%s", n, logs.String())
	}
}

// A kind a newer harness sends is dropped without a word, as an unknown event
// is.
func TestUnknownWaitingKindIsIgnoredSilently(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	var got []gotReport
	h := Handler{Name: "m", Version: "1", OnReport: func(e ReportEvent, token string) {
		got = append(got, gotReport{e, token})
	}}
	pingAfter(t, h,
		`{"jsonrpc":"2.0","method":"notifications/channels/report","params":{"event":"waiting","waiting":{"kind":"dialog","name":"x"}}}`)
	if len(got) != 0 || logs.Len() != 0 {
		t.Errorf("an unknown kind reached OnReport %+v or was logged %q", got, logs.String())
	}
}

func TestParseWaitingRefusesABadToken(t *testing.T) {
	for _, tok := range []string{"tool", `{"kind":"tool","name":"x","since":"soon"}`} {
		if _, err := ParseWaiting(tok); err == nil {
			t.Errorf("ParseWaiting(%q) took it", tok)
		}
	}
}

// redactVectors is mirrored in channels.tools' waiting.test.ts: a provider's
// error can echo a key, so token-like runs go before the text leaves.
var redactVectors = []struct{ in, want string }{
	{"You have hit your usage limit. Your limit will reset at 3am (Europe/Berlin).", "You have hit your usage limit. Your limit will reset at 3am (Europe/Berlin)."},
	{"Incorrect API key provided: sk-...abcd. Check your key.", "Incorrect API key provided: [redacted]. Check your key."},
	{"auth failed: Bearer abc.def and token ghp_0123456789abcdefABCDEF0123456789abcd", "auth failed: [redacted] and token [redacted]"},
	{"slack xoxb-123-456-abc denied; pk-live_x too", "slack [redacted] denied; [redacted] too"},
	{"request req_011CVabcdefghijklmnopq failed", "request [redacted] failed"},
}

func TestRedactSecrets(t *testing.T) {
	for _, v := range redactVectors {
		if got := RedactSecrets(v.in); got != v.want {
			t.Errorf("RedactSecrets(%q) = %q, want %q", v.in, got, v.want)
		}
	}
}

// A provider error that echoes a key reaches the tool redacted.
func TestWaitingMessageIsRedacted(t *testing.T) {
	var token string
	h := Handler{Name: "m", Version: "1", OnReport: func(_ ReportEvent, tok string) { token = tok }}
	pingAfter(t, h,
		`{"jsonrpc":"2.0","method":"notifications/channels/report","params":{"event":"waiting","waiting":{"kind":"provider-error","message":"Incorrect API key provided: sk-proj-abcdefghijklmnopqrstuvwxyz0123","at":"2026-12-13T23:00:00Z"}}}`)
	w, err := ParseWaiting(token)
	if err != nil {
		t.Fatal(err)
	}
	if w.Message != "Incorrect API key provided: [redacted]" {
		t.Errorf("message %q", w.Message)
	}
}
