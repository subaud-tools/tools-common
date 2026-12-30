package wire

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Requests: what a system outside a workspace sends to it through billet,
// for a person to start as diazo work or decline. The sender calls with a
// key, no sign-in; billet checks the body (CheckSend) and saves it in the
// workspace's diazo scope with no machine running; diazo reads it there.
//
// A request is one problem of one sender (RequestID), its item in
// RequestPartition. Each time the sender sends that problem again is a
// Report, its item in the request's own ReportPartition. A report whose
// text and files are already there (ReportID) is not added twice.

// RequestState is where a request stands, as its sender reads it.
type RequestState string

// The states of a request.
const (
	// RequestWaiting: nobody has answered it yet, or it came back after it
	// was done (Request.Again).
	RequestWaiting RequestState = "waiting"
	// RequestStarted: it is diazo work now, not finished.
	RequestStarted RequestState = "started"
	// RequestDeclined: someone declined it; a report sent now is not kept.
	RequestDeclined RequestState = "declined"
	// RequestDone: its work is finished.
	RequestDone RequestState = "done"
)

// Values lists the states of a request.
func (RequestState) Values() []string {
	return []string{string(RequestWaiting), string(RequestStarted), string(RequestDeclined), string(RequestDone)}
}

// RequestPartition is the partition every request's item lives in, its sort
// key the request's id (RequestID).
const RequestPartition = "request"

// ReportPartition is the partition the reports of the request with id live
// in, each one's sort key its own id (ReportID).
func ReportPartition(id string) string { return RequestPartition + "#" + id }

// Request is a request's item's data. Sender is the name of the key it was
// sent with, Problem the sender's own name for the problem, and Title the
// first report's. Again marks one that came back after it was done. At is
// when it was first sent and Changed when it last changed.
//
// diazo sets the rest: Work, the id of the work made from it, and By and
// Reason, who declined it and what they typed. The sender is never sent
// them.
type Request struct {
	ID      string       `json:"id"`
	Sender  string       `json:"sender"`
	Problem string       `json:"problem"`
	Title   string       `json:"title"`
	State   RequestState `json:"state"`
	Again   bool         `json:"again,omitempty"`
	Work    string       `json:"work,omitempty"`
	At      time.Time    `json:"at"`
	Changed time.Time    `json:"changed"`
	By      string       `json:"by,omitempty"`
	Reason  string       `json:"reason,omitempty"`
}

// Report is a report's item's data: what one call sent, and At, when it was
// sent. Reporter is who noticed the problem, Happened when it happened,
// Findings what the sender already checked and Details the facts it gave;
// each is empty when the sender left it out.
type Report struct {
	ID       string          `json:"id"`
	Title    string          `json:"title"`
	Text     string          `json:"text"`
	Reporter string          `json:"reporter,omitempty"`
	Happened time.Time       `json:"happened,omitzero"`
	Findings string          `json:"findings,omitempty"`
	Details  []RequestDetail `json:"details,omitempty"`
	Links    []RequestLink   `json:"links,omitempty"`
	Files    []RequestFile   `json:"files,omitempty"`
	At       time.Time       `json:"at"`
}

// RequestDetail is one fact sent with a report, such as the version that was
// running: what it is and what it was.
type RequestDetail struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// RequestLink is a link sent with a report: an http or https address and
// what to call it.
type RequestLink struct {
	URL   string `json:"url"`
	Title string `json:"title"`
}

// RequestFile is a file sent with a report, never its bytes: the name it was
// sent with, its path in the workspace's diazo scope (FileKey), its size and
// the SHA-256 of its bytes (lower-case hex).
type RequestFile struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// SendRequest is the body of a sender's call. Problem, Title and Text are
// needed, and the rest is as in Report, a field that is "" being one not
// sent; CheckSend says what each may hold. Happened is the time as the sender
// wrote it (ParseHappened), so a bad one is refused by name.
type SendRequest struct {
	Problem  string            `json:"problem"`
	Title    string            `json:"title"`
	Text     string            `json:"text"`
	Reporter string            `json:"reporter,omitempty"`
	Happened string            `json:"happened,omitempty"`
	Findings string            `json:"findings,omitempty"`
	Details  []RequestDetail   `json:"details,omitempty"`
	Links    []RequestLink     `json:"links,omitempty"`
	Files    []RequestFileBody `json:"files,omitempty"`
}

// RequestFileBody is a file in a sender's body: its bare name and its bytes,
// in base64 in the JSON.
type RequestFileBody struct {
	Name    string `json:"name"`
	Content []byte `json:"content"`
}

// SendResponse answers a sender's call, and its read of a problem's state.
type SendResponse struct {
	Problem string       `json:"problem"`
	State   RequestState `json:"state"`
}

// The limits of a sender's body. Characters are Unicode code points, and a
// file's bytes are counted after base64.
const (
	// MaxRequestProblem is the most characters a problem's name has.
	MaxRequestProblem = 100
	// MaxRequestTitle is the most characters a title has.
	MaxRequestTitle = 200
	// MaxRequestText is the most characters a text has.
	MaxRequestText = 20_000
	// MaxRequestReporter is the most characters a reporter has.
	MaxRequestReporter = 100
	// MaxRequestFindings is the most characters findings have.
	MaxRequestFindings = 20_000
	// MaxRequestDetails is the most details one call carries.
	MaxRequestDetails = 20
	// MaxRequestDetailName is the most characters a detail's name has.
	MaxRequestDetailName = 60
	// MaxRequestDetailValue is the most characters a detail's value has.
	MaxRequestDetailValue = 500
	// MaxRequestLinks is the most links one call carries.
	MaxRequestLinks = 5
	// MaxRequestFiles is the most files one call carries.
	MaxRequestFiles = 5
	// MaxRequestFileBytes is the most bytes one call's files hold together.
	MaxRequestFileBytes = 4_000_000
)

// RequestID is the id of sender's request about problem: the first 24 hex
// digits of the SHA-256 of the two, joined by a zero byte. A key's name holds
// no control character, so no two pairs join to the same bytes.
func RequestID(sender, problem string) string {
	sum := sha256.Sum256([]byte(sender + "\x00" + problem))
	return hex.EncodeToString(sum[:])[:24]
}

// ReportID is the id of the report r sends: the SHA-256 (lower-case hex) of
// its text and each file's name and bytes, in the order sent. Its title,
// reporter, happened, findings, details and links don't count. Each part goes
// in after its length (8 bytes, big-endian), so no two reports run together to
// the same bytes.
func ReportID(r SendRequest) string {
	h := sha256.New()
	add := func(part []byte) {
		h.Write(binary.BigEndian.AppendUint64(nil, uint64(len(part))))
		h.Write(part)
	}
	add([]byte(r.Text))
	for _, f := range r.Files {
		add([]byte(f.Name))
		add(f.Content)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// ParseHappened reads a sender's happened: an RFC 3339 time, which has its
// zone. A time that JSON can't hold, such as one at +24:00, is refused too, so
// any it takes can be saved in a Report.
func ParseHappened(s string) (time.Time, error) {
	var t time.Time
	err := t.UnmarshalText([]byte(s))
	if err == nil {
		_, err = t.MarshalText()
	}
	if err != nil {
		return time.Time{}, errors.New("not a time with its zone, such as 2026-12-29T18:12:00Z")
	}
	return t, nil
}

// CheckSend checks a sender's body before anything is saved; the message
// starts with the field it is about. CodeTooLarge: a field over its limit
// above. CodeBadRequest: a problem, title or text that is missing or blank, a
// reporter, happened or findings that is blank but not "", a happened that
// ParseHappened refuses, a detail whose name or value is missing or blank, a
// title, reporter or detail's name of more than one line, a link with no title
// or whose url is not http or https with a host, a file whose name is not a
// bare name (empty, . or .., or holding a /, a \ or a control character), or
// any of them not valid UTF-8.
//
// It returns a *Error, not an error: compare it with nil before handing it on
// as one.
func CheckSend(r SendRequest) *Error {
	if err := checkSendText("problem", r.Problem, MaxRequestProblem); err != nil {
		return err
	}
	if err := checkSendLine("title", r.Title, MaxRequestTitle); err != nil {
		return err
	}
	if err := checkSendText("text", r.Text, MaxRequestText); err != nil {
		return err
	}

	if r.Reporter != "" {
		if err := checkSendLine("reporter", r.Reporter, MaxRequestReporter); err != nil {
			return err
		}
	}
	if r.Happened != "" {
		if _, err := ParseHappened(r.Happened); err != nil {
			return sendError(CodeBadRequest, "happened", "%v", err)
		}
	}
	if r.Findings != "" {
		if err := checkSendText("findings", r.Findings, MaxRequestFindings); err != nil {
			return err
		}
	}
	if n := len(r.Details); n > MaxRequestDetails {
		return sendError(CodeTooLarge, "details", "%d of them, at most %d", n, MaxRequestDetails)
	}
	for i, d := range r.Details {
		field := fmt.Sprintf("details[%d]", i)
		if err := checkSendLine(field+".name", d.Name, MaxRequestDetailName); err != nil {
			return err
		}
		if err := checkSendText(field+".value", d.Value, MaxRequestDetailValue); err != nil {
			return err
		}
	}

	if n := len(r.Links); n > MaxRequestLinks {
		return sendError(CodeTooLarge, "links", "%d of them, at most %d", n, MaxRequestLinks)
	}
	for i, l := range r.Links {
		field := fmt.Sprintf("links[%d]", i)
		u, err := url.Parse(l.URL)
		if err != nil || !utf8.ValidString(l.URL) || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return sendError(CodeBadRequest, field+".url", "not an http or https address")
		}
		if err := checkSendFilled(field+".title", l.Title); err != nil {
			return err
		}
	}

	if n := len(r.Files); n > MaxRequestFiles {
		return sendError(CodeTooLarge, "files", "%d of them, at most %d", n, MaxRequestFiles)
	}
	total := 0
	for i, f := range r.Files {
		if !bareName(f.Name) {
			return sendError(CodeBadRequest, fmt.Sprintf("files[%d].name", i), "not a bare file name")
		}
		total += len(f.Content)
	}
	if total > MaxRequestFileBytes {
		return sendError(CodeTooLarge, "files", "%d bytes in all, at most %d", total, MaxRequestFileBytes)
	}
	return nil
}

func sendError(code, field, format string, args ...any) *Error {
	return &Error{Code: code, Message: field + ": " + fmt.Sprintf(format, args...)}
}

// checkSendFilled checks that a field is there and is UTF-8.
func checkSendFilled(field, s string) *Error {
	if strings.TrimSpace(s) == "" {
		return sendError(CodeBadRequest, field, "missing or blank")
	}
	if !utf8.ValidString(s) {
		return sendError(CodeBadRequest, field, "not UTF-8")
	}
	return nil
}

// checkSendText is checkSendFilled for a field of at most limit characters.
func checkSendText(field, s string, limit int) *Error {
	if err := checkSendFilled(field, s); err != nil {
		return err
	}
	if n := utf8.RuneCountInString(s); n > limit {
		return sendError(CodeTooLarge, field, "%d characters, at most %d", n, limit)
	}
	return nil
}

// checkSendLine is checkSendText for a field of one line.
func checkSendLine(field, s string, limit int) *Error {
	if err := checkSendText(field, s, limit); err != nil {
		return err
	}
	if strings.ContainsAny(s, "\n\r\v\f\u0085\u2028\u2029") {
		return sendError(CodeBadRequest, field, "more than one line")
	}
	return nil
}

// bareName reports whether name is a file's name alone, with no path. A
// backslash is refused too: CheckFilePath takes none, so the file saved under
// such a name could not be read back.
func bareName(name string) bool {
	return name != "" && name != "." && name != ".." && utf8.ValidString(name) &&
		!strings.ContainsAny(name, `/\`) && !strings.ContainsFunc(name, unicode.IsControl)
}
