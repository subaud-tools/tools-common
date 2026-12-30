package wire

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

func goodSend() SendRequest {
	return SendRequest{
		Problem: "upload-fails",
		Title:   "Uploads fail",
		Text:    "Every upload since noon failed.",
		Links:   []RequestLink{{URL: "https://example.com/log", Title: "The log"}},
		Files:   []RequestFileBody{{Name: "report.json", Content: []byte("{}")}},

		Reporter: "Sam",
		Happened: "2026-12-29T18:12:00Z",
		Findings: "Still broken on 1.4.2.",
		Details:  []RequestDetail{{Name: "Service", Value: "uploads"}},
	}
}

// The states are what a sender reads, in the order a request takes them.
func TestRequestStateValues(t *testing.T) {
	want := []string{"waiting", "started", "declined", "done"}
	if got := RequestState("").Values(); !reflect.DeepEqual(got, want) {
		t.Errorf("Values() = %q, want %q", got, want)
	}
}

// A sender's body has exactly the documented fields, a file's content in
// base64, and its answer the problem and the state.
func TestSendJSON(t *testing.T) {
	const body = `{"problem":"p","title":"t","text":"x","reporter":"r","happened":"2026-12-29T18:12:00Z","findings":"f","details":[{"name":"n","value":"v"}],"links":[{"url":"https://e.com","title":"l"}],"files":[{"name":"a.txt","content":"aGk="}]}`
	want := SendRequest{Problem: "p", Title: "t", Text: "x",
		Reporter: "r", Happened: "2026-12-29T18:12:00Z", Findings: "f",
		Details: []RequestDetail{{Name: "n", Value: "v"}},
		Links:   []RequestLink{{URL: "https://e.com", Title: "l"}},
		Files:   []RequestFileBody{{Name: "a.txt", Content: []byte("hi")}}}
	var got SendRequest
	if err := json.Unmarshal([]byte(body), &got); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("decoded %+v, %v; want %+v", got, err, want)
	}
	if b, err := json.Marshal(want); err != nil || string(b) != body {
		t.Errorf("encoded %s, %v; want %s", b, err, body)
	}
	if b, err := json.Marshal(SendResponse{Problem: "p", State: RequestWaiting}); err != nil || string(b) != `{"problem":"p","state":"waiting"}` {
		t.Errorf("answer %s, %v", b, err)
	}
}

// A report keeps who, when, what was found and the facts under the names the
// sender used, and one sent without them has none of those names.
func TestReportJSON(t *testing.T) {
	at := time.Date(2026, 12, 29, 18, 12, 0, 0, time.UTC)
	for _, c := range []struct {
		report Report
		want   string
	}{
		{Report{ID: "i", Title: "t", Text: "x", At: at},
			`{"id":"i","title":"t","text":"x","at":"2026-12-29T18:12:00Z"}`},
		{Report{ID: "i", Title: "t", Text: "x", Reporter: "r", Happened: at, Findings: "f", Details: []RequestDetail{{Name: "n", Value: "v"}}, At: at},
			`{"id":"i","title":"t","text":"x","reporter":"r","happened":"2026-12-29T18:12:00Z","findings":"f","details":[{"name":"n","value":"v"}],"at":"2026-12-29T18:12:00Z"}`},
	} {
		if b, err := json.Marshal(c.report); err != nil || string(b) != c.want {
			t.Errorf("encoded %s, %v; want %s", b, err, c.want)
		}
	}
}

// A report with every counted field at its limit fits in one item, even when
// each character takes the most bytes JSON gives one (six, as \u003c).
func TestReportFitsItem(t *testing.T) {
	full := func(n int) string { return strings.Repeat("<", n) }
	r := Report{Title: full(MaxRequestTitle), Text: full(MaxRequestText), Reporter: full(MaxRequestReporter), Findings: full(MaxRequestFindings)}
	for range MaxRequestDetails {
		r.Details = append(r.Details, RequestDetail{Name: full(MaxRequestDetailName), Value: full(MaxRequestDetailValue)})
	}
	if b, err := json.Marshal(r); err != nil || len(b) > MaxItemData {
		t.Errorf("a full report is %d bytes, %v; at most %d", len(b), err, MaxItemData)
	}
}

// A time is read with its zone, and refused without one or when it could not
// be saved.
func TestParseHappened(t *testing.T) {
	want := time.Date(2026, 12, 29, 18, 12, 0, 0, time.UTC)
	for _, s := range []string{"2026-12-29T18:12:00Z", "2026-12-29T13:12:00-05:00"} {
		if got, err := ParseHappened(s); err != nil || !got.Equal(want) {
			t.Errorf("ParseHappened(%q) = %v, %v; want %v", s, got, err, want)
		}
	}
	for _, s := range []string{"", "2026-12-29", "2026-12-29T18:12:00", "2026-12-29T18:12:00+24:00", "yesterday"} {
		if got, err := ParseHappened(s); err == nil {
			t.Errorf("ParseHappened(%q) = %v, want an error", s, got)
		}
	}
}

// A body is taken at each limit and refused one past it, with the code and
// the field in the message.
func TestCheckSend(t *testing.T) {
	links := func(n int) []RequestLink {
		out := make([]RequestLink, n)
		for i := range out {
			out[i] = RequestLink{URL: "http://example.com", Title: "a"}
		}
		return out
	}
	files := func(sizes ...int) []RequestFileBody {
		out := make([]RequestFileBody, len(sizes))
		for i, n := range sizes {
			out[i] = RequestFileBody{Name: "a", Content: make([]byte, n)}
		}
		return out
	}
	details := func(n int) []RequestDetail {
		out := make([]RequestDetail, n)
		for i := range out {
			out[i] = RequestDetail{Name: "a", Value: "b"}
		}
		return out
	}
	// The fourth of four, so the message has to count them.
	detailed := func(name, value string) func(*SendRequest) {
		return func(r *SendRequest) { r.Details = append(details(3), RequestDetail{Name: name, Value: value}) }
	}
	named := func(name string) func(*SendRequest) {
		return func(r *SendRequest) { r.Files = []RequestFileBody{{Name: name}} }
	}
	linked := func(url, title string) func(*SendRequest) {
		return func(r *SendRequest) { r.Links = []RequestLink{{URL: url, Title: title}} }
	}
	for _, c := range []struct {
		name  string
		edit  func(*SendRequest)
		code  string // "" is taken
		field string
	}{
		{"good", func(*SendRequest) {}, "", ""},
		{"no links or files", func(r *SendRequest) { r.Links, r.Files = nil, nil }, "", ""},
		{"problem, title and text alone", func(r *SendRequest) {
			*r = SendRequest{Problem: r.Problem, Title: r.Title, Text: r.Text}
		}, "", ""},

		// Characters, not bytes: é is two bytes.
		{"problem at limit", func(r *SendRequest) { r.Problem = strings.Repeat("é", 100) }, "", ""},
		{"problem past limit", func(r *SendRequest) { r.Problem = strings.Repeat("é", 101) }, CodeTooLarge, "problem"},
		{"problem blank", func(r *SendRequest) { r.Problem = " \t" }, CodeBadRequest, "problem"},
		{"problem not UTF-8", func(r *SendRequest) { r.Problem = "\xff" }, CodeBadRequest, "problem"},

		{"title at limit", func(r *SendRequest) { r.Title = strings.Repeat("é", 200) }, "", ""},
		{"title past limit", func(r *SendRequest) { r.Title = strings.Repeat("é", 201) }, CodeTooLarge, "title"},
		{"title blank", func(r *SendRequest) { r.Title = " " }, CodeBadRequest, "title"},
		{"title of two lines", func(r *SendRequest) { r.Title = "a\nb" }, CodeBadRequest, "title"},
		{"title not UTF-8", func(r *SendRequest) { r.Title = "\xff" }, CodeBadRequest, "title"},

		{"text at limit", func(r *SendRequest) { r.Text = strings.Repeat("é", 20_000) }, "", ""},
		{"text past limit", func(r *SendRequest) { r.Text = strings.Repeat("é", 20_001) }, CodeTooLarge, "text"},
		{"text missing", func(r *SendRequest) { r.Text = "" }, CodeBadRequest, "text"},
		{"text not UTF-8", func(r *SendRequest) { r.Text = "\xff" }, CodeBadRequest, "text"},

		{"reporter at limit", func(r *SendRequest) { r.Reporter = strings.Repeat("é", 100) }, "", ""},
		{"reporter past limit", func(r *SendRequest) { r.Reporter = strings.Repeat("é", 101) }, CodeTooLarge, "reporter"},
		{"reporter blank", func(r *SendRequest) { r.Reporter = " " }, CodeBadRequest, "reporter"},
		{"reporter of two lines", func(r *SendRequest) { r.Reporter = "a\nb" }, CodeBadRequest, "reporter"},
		{"reporter not UTF-8", func(r *SendRequest) { r.Reporter = "\xff" }, CodeBadRequest, "reporter"},

		{"happened with an offset", func(r *SendRequest) { r.Happened = "2026-12-29T13:12:00-05:00" }, "", ""},
		{"happened with no zone", func(r *SendRequest) { r.Happened = "2026-12-29T18:12:00" }, CodeBadRequest, "happened"},
		{"happened blank", func(r *SendRequest) { r.Happened = " " }, CodeBadRequest, "happened"},

		{"findings at limit", func(r *SendRequest) { r.Findings = strings.Repeat("é", 20_000) }, "", ""},
		{"findings past limit", func(r *SendRequest) { r.Findings = strings.Repeat("é", 20_001) }, CodeTooLarge, "findings"},
		{"findings of two lines", func(r *SendRequest) { r.Findings = "a\nb" }, "", ""},
		{"findings blank", func(r *SendRequest) { r.Findings = "\n" }, CodeBadRequest, "findings"},
		{"findings not UTF-8", func(r *SendRequest) { r.Findings = "\xff" }, CodeBadRequest, "findings"},

		{"details at limit", func(r *SendRequest) { r.Details = details(20) }, "", ""},
		{"details past limit", func(r *SendRequest) { r.Details = details(21) }, CodeTooLarge, "details"},
		{"detail name at limit", detailed(strings.Repeat("é", 60), "b"), "", ""},
		{"detail name past limit", detailed(strings.Repeat("é", 61), "b"), CodeTooLarge, "details[3].name"},
		{"detail name missing", detailed("", "b"), CodeBadRequest, "details[3].name"},
		{"detail name of two lines", detailed("a\nb", "b"), CodeBadRequest, "details[3].name"},
		{"detail name not UTF-8", detailed("\xff", "b"), CodeBadRequest, "details[3].name"},
		{"detail value at limit", detailed("a", strings.Repeat("é", 500)), "", ""},
		{"detail value past limit", detailed("a", strings.Repeat("é", 501)), CodeTooLarge, "details[3].value"},
		{"detail value of two lines", detailed("a", "b\nc"), "", ""},
		{"detail value missing", detailed("a", ""), CodeBadRequest, "details[3].value"},
		{"detail value blank", detailed("a", " "), CodeBadRequest, "details[3].value"},
		{"detail value not UTF-8", detailed("a", "\xff"), CodeBadRequest, "details[3].value"},

		{"links at limit", func(r *SendRequest) { r.Links = links(5) }, "", ""},
		{"links past limit", func(r *SendRequest) { r.Links = links(6) }, CodeTooLarge, "links"},
		{"link not http", linked("javascript:alert(1)", "a"), CodeBadRequest, "links[0].url"},
		{"link with no host", linked("https:///x", "a"), CodeBadRequest, "links[0].url"},
		{"link with no url", linked("", "a"), CodeBadRequest, "links[0].url"},
		{"link with no title", linked("https://example.com", ""), CodeBadRequest, "links[0].title"},
		{"link title not UTF-8", linked("https://example.com", "\xff"), CodeBadRequest, "links[0].title"},

		{"files at limit", func(r *SendRequest) { r.Files = files(1, 1, 1, 1, 1) }, "", ""},
		{"files past limit", func(r *SendRequest) { r.Files = files(1, 1, 1, 1, 1, 1) }, CodeTooLarge, "files"},
		{"file bytes at limit", func(r *SendRequest) { r.Files = files(3_999_999, 1) }, "", ""},
		{"file bytes past limit", func(r *SendRequest) { r.Files = files(3_999_999, 2) }, CodeTooLarge, "files"},
		{"file with no name", named(""), CodeBadRequest, "files[0].name"},
		{"file named .", named("."), CodeBadRequest, "files[0].name"},
		{"file named ..", named(".."), CodeBadRequest, "files[0].name"},
		{"file named with a slash", named("a/b"), CodeBadRequest, "files[0].name"},
		{"file named with a backslash", named(`a\b`), CodeBadRequest, "files[0].name"},
		{"file named with a control character", named("a\x00b"), CodeBadRequest, "files[0].name"},
		{"file name not UTF-8", named("\xff"), CodeBadRequest, "files[0].name"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := goodSend()
			c.edit(&r)
			err := CheckSend(r)
			if c.code == "" {
				if err != nil {
					t.Fatalf("CheckSend = %v, want nil", err)
				}
				return
			}
			if err == nil || err.Code != c.code || !strings.HasPrefix(err.Message, c.field+":") {
				t.Fatalf("CheckSend = %v, want %s naming %s", err, c.code, c.field)
			}
		})
	}
}

// A request's id is its sender's and its problem's together: another sender
// with the same problem has another. The value is pinned, since both repos
// and what is stored rely on it.
func TestRequestID(t *testing.T) {
	// printf 'timewalk reports\0upload-fails' | sha256sum | cut -c1-24
	if got, want := RequestID("timewalk reports", "upload-fails"), "67552443932d68a901a3b6c9"; got != want {
		t.Errorf("RequestID = %q, want %q", got, want)
	}
	if RequestID("a", "p") == RequestID("b", "p") {
		t.Error("two senders with one problem name share an id")
	}
	if RequestID("ab", "c") == RequestID("a", "bc") {
		t.Error("the sender and the problem run together")
	}
}

// A report's id is its text's and its files': the same ones again are the
// same report, whatever its title and the rest say.
func TestReportID(t *testing.T) {
	id := ReportID(goodSend())
	if len(id) != 64 {
		t.Errorf("ReportID = %q, want 64 hex digits", id)
	}
	for name, edit := range map[string]func(*SendRequest){
		"title":    func(r *SendRequest) { r.Title = "Another title" },
		"reporter": func(r *SendRequest) { r.Reporter = "Kim" },
		"happened": func(r *SendRequest) { r.Happened = "2026-12-30T18:12:00Z" },
		"findings": func(r *SendRequest) { r.Findings = "" },
		"detail":   func(r *SendRequest) { r.Details[0].Value = "downloads" },
	} {
		r := goodSend()
		edit(&r)
		if ReportID(r) != id {
			t.Errorf("%s: a change alone changed the id", name)
		}
	}
	for name, edit := range map[string]func(*SendRequest){
		"text":      func(r *SendRequest) { r.Text += "." },
		"file byte": func(r *SendRequest) { r.Files[0].Content = []byte("{]") },
		"file name": func(r *SendRequest) { r.Files[0].Name = "other.json" },
		"no file":   func(r *SendRequest) { r.Files = nil },
	} {
		r := goodSend()
		edit(&r)
		if ReportID(r) == id {
			t.Errorf("%s: a change kept the id", name)
		}
	}

	split := func(name, content string) string {
		return ReportID(SendRequest{Text: "x", Files: []RequestFileBody{{Name: name, Content: []byte(content)}}})
	}
	if split("ab", "c") == split("a", "bc") {
		t.Error("a file's name and bytes run together")
	}
}

// A request's reports are in a partition of their own, by its id.
func TestReportPartition(t *testing.T) {
	if RequestPartition != "request" || ReportPartition("abc") != "request#abc" {
		t.Errorf("partitions %q and %q", RequestPartition, ReportPartition("abc"))
	}
}
