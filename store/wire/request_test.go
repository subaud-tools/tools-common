package wire

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func goodSend() SendRequest {
	return SendRequest{
		Problem: "upload-fails",
		Title:   "Uploads fail",
		Text:    "Every upload since noon failed.",
		Links:   []RequestLink{{URL: "https://example.com/log", Title: "The log"}},
		Files:   []RequestFileBody{{Name: "report.json", Content: []byte("{}")}},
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
	const body = `{"problem":"p","title":"t","text":"x","links":[{"url":"https://e.com","title":"l"}],"files":[{"name":"a.txt","content":"aGk="}]}`
	want := SendRequest{Problem: "p", Title: "t", Text: "x",
		Links: []RequestLink{{URL: "https://e.com", Title: "l"}},
		Files: []RequestFileBody{{Name: "a.txt", Content: []byte("hi")}}}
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
// same report, whatever its title.
func TestReportID(t *testing.T) {
	id := ReportID(goodSend())
	if len(id) != 64 {
		t.Errorf("ReportID = %q, want 64 hex digits", id)
	}
	same := goodSend()
	same.Title = "Another title"
	if ReportID(same) != id {
		t.Error("a changed title alone changed the id")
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
