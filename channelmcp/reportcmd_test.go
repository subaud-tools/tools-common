package channelmcp

import (
	"bytes"
	"errors"
	"testing"
	"time"

	tools "github.com/subaud-tools/tools-common"
)

type delivered struct {
	Session string
	Event   ReportEvent
	Token   string
}

// reportApp mounts ReportCommand the one way a tool does and records what it
// delivers.
func reportApp(t *testing.T, fail error) (*tools.App, *[]delivered) {
	t.Helper()
	var got []delivered
	app := tools.New(tools.Config{Name: "diazo", Domain: "diazo.subaud.tools"})
	app.Register(ReportCommand(func(session string, e ReportEvent, token string) error {
		got = append(got, delivered{session, e, token})
		return fail
	}))
	return app, &got
}

func claudeSession(t *testing.T, id string) {
	t.Helper()
	t.Setenv("AGENT_SESSION_CHILD", "")
	t.Setenv("AGENT_SESSION_ID", "")
	t.Setenv("CLAUDE_CODE_SESSION_ID", id)
}

func TestReportCommandDeliversLandedAndTurnEnded(t *testing.T) {
	claudeSession(t, "cc-1")
	app, got := reportApp(t, nil)
	var out, errw bytes.Buffer
	if code := app.Dispatch([]string{"report", "landed", "t7"}, &out, &errw); code != 0 {
		t.Fatalf("report landed exit %d: %s", code, errw.String())
	}
	if code := app.Dispatch([]string{"report", "turn-ended"}, &out, &errw); code != 0 {
		t.Fatalf("report turn-ended exit %d: %s", code, errw.String())
	}
	want := []delivered{{"cc-1", ReportLanded, "t7"}, {"cc-1", ReportTurnEnded, ""}}
	if len(*got) != 2 || (*got)[0] != want[0] || (*got)[1] != want[1] {
		t.Fatalf("delivered %+v, want %+v", *got, want)
	}
	if out.Len() != 0 {
		t.Errorf("report printed %q; it prints nothing", out.String())
	}
}

// The Claude Code plugin runs `report held <token>` when a line's submit is
// still pending after a second: the agent is mid-turn.
func TestReportCommandDeliversHeld(t *testing.T) {
	claudeSession(t, "cc-1")
	app, got := reportApp(t, nil)
	var errw bytes.Buffer
	if code := app.Dispatch([]string{"report", "held", "t7"}, &bytes.Buffer{}, &errw); code != 0 {
		t.Fatalf("report held exit %d: %s", code, errw.String())
	}
	if want := (delivered{"cc-1", ReportHeld, "t7"}); len(*got) != 1 || (*got)[0] != want {
		t.Fatalf("delivered %+v, want %+v", *got, want)
	}
}

// A bridge child's turns belong to the hosting pi session, whose channel
// reports for it: the command delivers nothing, as watch hears nothing.
func TestReportCommandIsQuietInABridgeChild(t *testing.T) {
	t.Setenv("CLAUDE_CODE_SESSION_ID", "cc-1")
	t.Setenv("AGENT_SESSION_ID", "pi-1")
	t.Setenv("AGENT_SESSION_CHILD", "1")
	app, got := reportApp(t, nil)
	if code := app.Dispatch([]string{"report", "turn-ended"}, &bytes.Buffer{}, &bytes.Buffer{}); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if len(*got) != 0 {
		t.Fatalf("a bridge child delivered %+v", *got)
	}
}

// The Claude Code plugin runs `report activity working|idle` whenever its
// session starts or stops working.
func TestReportCommandDeliversActivity(t *testing.T) {
	claudeSession(t, "cc-1")
	app, got := reportApp(t, nil)
	for _, w := range []string{"working", "idle"} {
		var errw bytes.Buffer
		if code := app.Dispatch([]string{"report", "activity", w}, &bytes.Buffer{}, &errw); code != 0 {
			t.Fatalf("report activity %s exit %d: %s", w, code, errw.String())
		}
	}
	want := []delivered{{"cc-1", ReportActivity, ActivityWorking}, {"cc-1", ReportActivity, ActivityIdle}}
	if len(*got) != 2 || (*got)[0] != want[0] || (*got)[1] != want[1] {
		t.Fatalf("delivered %+v, want %+v", *got, want)
	}
}

func TestReportCommandRefusesBadArguments(t *testing.T) {
	claudeSession(t, "cc-1")
	app, got := reportApp(t, nil)
	for _, args := range [][]string{{}, {"landed"}, {"landed", ""}, {"landed", "t7", "x"}, {"turn-ended", "t7"}, {"held"}, {"held", ""}, {"held", "t7", "x"}, {"turn_ended"}, {"activity"}, {"activity", ""}, {"activity", "busy"}, {"activity", "true"}, {"activity", "working", "x"}} {
		if code := app.Dispatch(append([]string{"report"}, args...), &bytes.Buffer{}, &bytes.Buffer{}); code != 2 {
			t.Errorf("report %q: exit %d, want 2", args, code)
		}
	}
	if len(*got) != 0 {
		t.Fatalf("bad arguments delivered %+v", *got)
	}
}

func TestReportCommandFailsWhenDeliveryFails(t *testing.T) {
	claudeSession(t, "cc-1")
	app, _ := reportApp(t, errors.New("serve is not running"))
	var errw bytes.Buffer
	if code := app.Dispatch([]string{"report", "landed", "t7"}, &bytes.Buffer{}, &errw); code != 1 || !bytes.Contains(errw.Bytes(), []byte("serve is not running")) {
		t.Fatalf("exit %d, stderr %q", code, errw.String())
	}
}

func TestReportCommandNeedsASession(t *testing.T) {
	claudeSession(t, "")
	app, got := reportApp(t, nil)
	if code := app.Dispatch([]string{"report", "turn-ended"}, &bytes.Buffer{}, &bytes.Buffer{}); code != 1 || len(*got) != 0 {
		t.Fatalf("exit %d, delivered %+v", code, *got)
	}
}

// The Claude Code plugin runs `report waiting tool <name> <since>` when a
// tool call has run a while and `report waiting none` when none does.
func TestReportCommandDeliversWaiting(t *testing.T) {
	claudeSession(t, "cc-1")
	app, got := reportApp(t, nil)
	for _, args := range [][]string{{"waiting", "tool", "request_secret", "2026-12-13T21:36:00.250Z"}, {"waiting", "none"}} {
		var errw bytes.Buffer
		if code := app.Dispatch(append([]string{"report"}, args...), &bytes.Buffer{}, &errw); code != 0 {
			t.Fatalf("report %q exit %d: %s", args, code, errw.String())
		}
	}
	if len(*got) != 2 || (*got)[0].Event != ReportWaiting || (*got)[1] != (delivered{"cc-1", ReportWaiting, ""}) {
		t.Fatalf("delivered %+v", *got)
	}
	w, err := ParseWaiting((*got)[0].Token)
	if err != nil || w.Kind != WaitingTool || w.Name != "request_secret" || !w.Since.Equal(time.Date(2026, 12, 13, 21, 36, 0, 25e7, time.UTC)) {
		t.Fatalf("ParseWaiting(%q) = %+v, %v", (*got)[0].Token, w, err)
	}
}

func TestReportCommandRefusesBadWaiting(t *testing.T) {
	claudeSession(t, "cc-1")
	app, got := reportApp(t, nil)
	for _, args := range [][]string{{"waiting"}, {"waiting", "tool"}, {"waiting", "tool", "x"}, {"waiting", "tool", "", "2026-12-13T21:36:00Z"}, {"waiting", "tool", "x", "soon"}, {"waiting", "none", "x"}} {
		if code := app.Dispatch(append([]string{"report"}, args...), &bytes.Buffer{}, &bytes.Buffer{}); code != 2 {
			t.Errorf("report %q: exit %d, want 2", args, code)
		}
	}
	if len(*got) != 0 {
		t.Fatalf("bad arguments delivered %+v", *got)
	}
}
