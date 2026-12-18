package storetest

import (
	"bufio"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/subaud-tools/tools-common/store"
	"github.com/subaud-tools/tools-common/store/local"
	"github.com/subaud-tools/tools-common/store/wire"
)

// Server is an in-process state API, served the way wire.StateOp says over
// a local backend per workspace and tool (in t's temporary folder, on
// Clock(t)), so a billet backend can run the conformance suite with no
// billet. It grants every workspace, and its websocket pushes each write
// as it commits (an item over wire.PushInlineMax key-only). It pages a
// snapshot as billet does (several pages, From before its head so the
// changes after it replay what the snapshot holds). A test can drop the
// sockets, push a frame, fail a changes page or a ticket, cut the
// connection at a snapshot page, and count tickets, pings and snapshots.
// With Delay it is as slow as billet over the internet, and it counts its
// state calls by kind (Calls).
//
// It moves files as billet does, over links to its own HTTP server in place
// of S3: files/put answers an upload link (good for LinkTTL, any number of
// times) that takes a PUT only of the size and SHA-256 it was made for, with
// the x-amz-checksum-sha256 header S3 checks; files/commit writes the
// pointer only when the bytes uploaded for the path have the size and hash
// it names, and refuses with bad_request otherwise; files/get answers a
// download link to the committed bytes.
//
// A person scope (wire.PersonScope) is that person's collection of the
// tool's records, kept with this server's URL as its place: it answers the
// collection ops as billet will, and only its owner's calls (CallAs says who
// calls). It holds no collection until NewCollection makes one or a
// handoff imports one. It answers the approval ops on a collection and the
// pointer ops on any person scope as billet does (wire.SignedCall), refuses
// an ordinary write to a person scope's reserved partitions, and serves its
// key document at wire.KeyPath, with its URL and the key Key returns. It
// doesn't take signed calls: billet does.
//
// It answers the layer API (wire.LayerOp) as billet does, in memory: the
// caller is the person CallAs names (their login is their subject here),
// and who shares a workspace with whom is what ShareWorkspace set.
type Server struct {
	// URL is the server's origin, for billet.Machine.
	URL string

	t      *testing.T
	srv    *httptest.Server
	ctx    context.Context
	cancel context.CancelFunc

	mu          sync.Mutex
	stores      map[scope]*local.Store
	heads       map[scope]int64
	tickets     map[string]ticket
	sockets     map[*socket]struct{}
	pageBatches int
	snapItems   int                  // most items on one snapshot page
	snaps       map[string]*snapshot // snapshots being paged, by id
	snapStarts  int
	dropAtPage  int // the snapshot page whose request is cut, 0 for none
	onChanges   func(after int64) error
	onTicket    func() error
	onGet       func(*wire.GetResponse)
	held        []held // pushes held by HoldPushes
	holding     bool
	silent      bool // pings go unanswered
	delay       time.Duration
	offline     bool // every call and socket is cut
	calls       map[wire.StateOp]int
	issued      int
	pings       int
	keyOnly     int
	links       map[string]fileLink   // by token
	uploaded    map[fileRef]fileBytes // what each path's upload link took
	as          string                // who calls a person scope; "" is its owner
	key         ed25519.PrivateKey
	pointers    map[scope]wire.Pointer // pointer/set's, by person scope
	layers      map[layerID]*layer     // published layers
	shared      map[[2]string]string   // the workspace each pair of people shares
}

// LinkTTL is how long a file link the server answers lasts, as billet's.
const LinkTTL = 15 * time.Minute

// linkPrefix starts every file link's path.
const linkPrefix = "/files/"

// fileRef names one file: its scope and path.
type fileRef struct {
	scope scope
	path  string
}

// fileLink is one link the server answered: an upload of size bytes with
// hash sha (hex), or a download.
type fileLink struct {
	file    fileRef
	upload  bool
	blob    bool // a layer's blob, read from the uploads
	size    int64
	sha     string
	expires time.Time
}

// fileBytes is an upload that arrived.
type fileBytes struct {
	data []byte
	sha  string
}

// snapshot is one snapshot being paged: its items and the From its last
// page names.
type snapshot struct {
	changes []wire.Change
	from    int64
}

type held struct {
	scope scope
	push  wire.Push
}

type ticket struct {
	scope   scope
	expires time.Time
}

// socket is one open websocket: the fan-out queues its frames in out, and
// its writer sends them in order.
type socket struct {
	scope scope
	out   chan wire.Push
	conn  *websocket.Conn
	done  chan struct{}
}

type scope struct {
	workspace string
	tool      wire.Tool
}

// Option configures NewServer.
type Option func(*Server)

// Delay makes the server answer each state call and send each push no
// sooner than d after the call arrived or the write committed, as a client
// sees billet over the internet (50 ms is typical). Zero, the default, is
// no delay.
func Delay(d time.Duration) Option { return func(s *Server) { s.delay = d } }

// NewServer starts a state API server for t, closed when t ends.
func NewServer(t *testing.T, opts ...Option) *Server {
	s := &Server{t: t, stores: map[scope]*local.Store{}, heads: map[scope]int64{},
		tickets: map[string]ticket{}, sockets: map[*socket]struct{}{}, pageBatches: 100,
		snapItems: 1000, snaps: map[string]*snapshot{}, calls: map[wire.StateOp]int{},
		links: map[string]fileLink{}, uploaded: map[fileRef]fileBytes{}, pointers: map[scope]wire.Pointer{},
		layers: map[layerID]*layer{}, shared: map[[2]string]string{}}
	_, s.key, _ = ed25519.GenerateKey(rand.Reader)
	for _, o := range opts {
		o(s)
	}
	s.ctx, s.cancel = context.WithCancel(context.Background())
	mux := http.NewServeMux()
	mux.HandleFunc("/socket", s.serveSocket)
	mux.HandleFunc(linkPrefix, s.serveLink)
	mux.HandleFunc(wire.KeyPath, s.serveKey)
	mux.HandleFunc(wire.LayersPrefix, s.serveLayers)
	mux.HandleFunc("/", s.serve)
	s.srv = httptest.NewServer(mux)
	s.URL = s.srv.URL
	t.Cleanup(s.close)
	return s
}

func (s *Server) close() {
	s.cancel()
	s.DropSockets()
	s.srv.Close()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, st := range s.stores {
		_ = st.Close()
	}
}

// PageBatches sets the most batches one changes page holds (100 at first).
func (s *Server) PageBatches(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pageBatches = n
}

// SnapshotItems sets the most items one snapshot page holds (1,000 at
// first).
func (s *Server) SnapshotItems(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.snapItems = n
}

// DropAtSnapshotPage cuts the network once, at the next request for a
// snapshot's page n (1 is the first): the sockets are dropped and that
// request's connection is closed with no answer.
func (s *Server) DropAtSnapshotPage(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dropAtPage = n
}

// Snapshots is how many snapshots the server has begun (first pages
// served).
func (s *Server) Snapshots() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapStarts
}

// OnChanges calls fn with the cursor of each changes call before it is
// answered; an error from fn is the answer (a *wire.Error as itself, any
// other as a 500). nil removes it.
func (s *Server) OnChanges(fn func(after int64) error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onChanges = fn
}

// OnTicket calls fn before each ticket is issued; an error from fn is the
// answer, as OnChanges's.
func (s *Server) OnTicket(fn func() error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onTicket = fn
}

// OnGet lets fn change each get's answer before it is sent (an item gone,
// or an older version), as an eventually consistent read might. nil
// removes it.
func (s *Server) OnGet(fn func(*wire.GetResponse)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onGet = fn
}

// HoldPushes keeps every write's push back until ReleasePushes.
func (s *Server) HoldPushes() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.holding = true
}

// ReleasePushes sends the held pushes, in reverse order when reversed, and
// stops holding.
func (s *Server) ReleasePushes(reversed bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.holding = false
	if reversed {
		slices.Reverse(s.held)
	}
	for _, h := range s.held {
		s.send(h.scope, h.push)
	}
	s.held = nil
}

// AnswerPings sets whether pings are answered (at first they are): a
// socket that answers none is a half-open one.
func (s *Server) AnswerPings(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.silent = !on
}

// send queues p to the scope's open sockets. The caller holds s.mu.
func (s *Server) send(sc scope, p wire.Push) {
	for so := range s.sockets {
		if so.scope == sc {
			s.queue(so, p)
		}
	}
}

// DropSockets closes every open websocket at once, as a network change
// would, and says how many it closed.
func (s *Server) DropSockets() int {
	s.mu.Lock()
	n := len(s.sockets)
	var conns []*websocket.Conn
	for so := range s.sockets {
		delete(s.sockets, so)
		close(so.done)
		if so.conn != nil {
			conns = append(conns, so.conn)
		}
	}
	s.mu.Unlock()
	for _, c := range conns {
		_ = c.CloseNow()
	}
	return n
}

// dropScope closes the scope's open websockets.
func (s *Server) dropScope(sc scope) {
	s.mu.Lock()
	var conns []*websocket.Conn
	for so := range s.sockets {
		if so.scope != sc {
			continue
		}
		delete(s.sockets, so)
		close(so.done)
		if so.conn != nil {
			conns = append(conns, so.conn)
		}
	}
	s.mu.Unlock()
	for _, c := range conns {
		_ = c.CloseNow()
	}
}

// Sockets is how many websockets are open.
func (s *Server) Sockets() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.sockets)
}

// Offline cuts the network while on: the open websockets are dropped, and
// every call and socket's connection is closed with no answer, as a client
// with no network sees it. Off, the server answers again.
func (s *Server) Offline(on bool) {
	s.mu.Lock()
	s.offline = on
	s.mu.Unlock()
	if on {
		s.DropSockets()
	}
}

// cutOff closes the request's connection with no answer when the server
// is offline, and says whether it did.
func (s *Server) cutOff(w http.ResponseWriter) bool {
	s.mu.Lock()
	off := s.offline
	s.mu.Unlock()
	if !off {
		return false
	}
	if hj, ok := w.(http.Hijacker); ok {
		if conn, _, err := hj.Hijack(); err == nil {
			_ = conn.Close()
			return true
		}
	}
	answer(w, http.StatusBadGateway, map[string]string{"error": "offline"})
	return true
}

// Push sends p to every open websocket.
func (s *Server) Push(p wire.Push) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for so := range s.sockets {
		s.queue(so, p)
	}
}

// Tickets is how many tickets the server has issued.
func (s *Server) Tickets() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.issued
}

// Pings is how many ping frames the server has answered.
func (s *Server) Pings() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pings
}

// Calls is how many state calls of each kind (get, query, write, changes,
// files/put, files/commit, files/get, ticket) have arrived since the start or the last
// ResetCalls; a kind with none is absent. Each is counted as it arrives,
// before any delay.
func (s *Server) Calls() map[wire.StateOp]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return maps.Clone(s.calls)
}

// ResetCalls sets every count Calls gives back to zero.
func (s *Server) ResetCalls() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = map[wire.StateOp]int{}
}

// KeyOnlyPushed is how many changes the server has pushed key-only.
func (s *Server) KeyOnlyPushed() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.keyOnly
}

// queue hands p to so's writer; a socket too far behind is dropped. The
// caller holds s.mu.
func (s *Server) queue(so *socket, p wire.Push) {
	select {
	case so.out <- p:
	default:
		delete(s.sockets, so)
		close(so.done)
	}
}

// fanOut follows the scope's store from its start and pushes each write, as
// it commits, to the scope's open sockets. With a delay, each push is due
// that long after its write committed: a second stage sends it then, so
// pushes of writes close together wait out their delays side by side.
func (s *Server) fanOut(sc scope, f store.Feed) {
	if s.delay == 0 {
		for b := range f.C() {
			if !b.Snapshot { // a snapshot is the store's start, not a write
				s.pushWrite(sc, b)
			}
		}
		return
	}
	type due struct {
		at time.Time
		b  wire.Batch
	}
	q := make(chan due, 4096)
	defer close(q)
	go func() {
		for d := range q {
			select {
			case <-time.After(time.Until(d.at)):
			case <-s.ctx.Done():
				return
			}
			s.pushWrite(sc, d.b)
		}
	}()
	for b := range f.C() {
		if b.Snapshot {
			continue
		}
		select {
		case q <- due{at: time.Now().Add(s.delay), b: b}:
		case <-s.ctx.Done():
			return
		}
	}
}

// pushWrite pushes one write's batch to the scope's open sockets, or holds
// it while HoldPushes holds them.
func (s *Server) pushWrite(sc scope, b wire.Batch) {
	pushed := wire.Batch{Seq: b.Seq, Changes: make([]wire.Change, len(b.Changes))}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, c := range b.Changes {
		if len(c.Item.Data) > wire.PushInlineMax {
			c = wire.Change{Item: wire.Item{Key: c.Item.Key, Seq: c.Item.Seq}, KeyOnly: true}
			s.keyOnly++
		}
		pushed.Changes[i] = c
	}
	p := wire.Push{Type: wire.PushChanges, Batches: []wire.Batch{pushed}}
	if s.holding {
		s.held = append(s.held, held{scope: sc, push: p})
	} else {
		s.send(sc, p)
	}
}

// Key is the key the server's key document names the public half of, for a
// test to sign calls with as this billet.
func (s *Server) Key() ed25519.PrivateKey { return s.key }

// serveKey answers a GET with the server's key document.
func (s *Server) serveKey(w http.ResponseWriter, r *http.Request) {
	if s.cutOff(w) {
		return
	}
	if r.Method != http.MethodGet {
		answer(w, http.StatusMethodNotAllowed, map[string]string{"error": "GET only"})
		return
	}
	answer(w, http.StatusOK, wire.KeyDocument{Address: s.URL, Key: s.key.Public().(ed25519.PublicKey)})
}

// CallAs makes every call to a person scope from now on login's, as
// billet reads the caller from the sign-in; "" (the default) is the scope's
// own person.
func (s *Server) CallAs(login string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.as = login
}

// NewCollection makes login's collection of tool's records here, with this
// server its authority at handoff 1.
func (s *Server) NewCollection(login string, tool wire.Tool) {
	if _, err := s.open(context.Background(), scope{workspace: wire.PersonScope(login), tool: tool}, true); err != nil {
		s.t.Fatal(err)
	}
}

// store is the scope's local store, opened on first use.
func (s *Server) store(ctx context.Context, sc scope) (*local.Store, error) {
	return s.open(ctx, sc, false)
}

// open is the scope's local store, opened on first use: a person scope's
// as a collection with this server as its place, made here when create.
func (s *Server) open(ctx context.Context, sc scope, create bool) (*local.Store, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st, ok := s.stores[sc]; ok {
		return st, nil
	}
	path := filepath.Join(s.t.TempDir(), string(sc.tool)+".db")
	var st *local.Store
	var err error
	if login, ok := wire.PersonOf(sc.workspace); ok {
		st, err = local.OpenCollection(ctx, path, sc.tool, login, local.CollectionOptions{Options: local.Options{Now: Clock(s.t).Now}, Place: s.URL, Create: create})
	} else {
		st, err = local.Open(ctx, path, sc.tool, local.Options{Now: Clock(s.t).Now})
	}
	if err != nil {
		return nil, err
	}
	f, err := st.Changes(s.ctx, 0)
	if err != nil {
		_ = st.Close()
		return nil, err
	}
	go s.fanOut(sc, f)
	s.stores[sc] = st
	return st, nil
}

// slowWriter holds a call's answer back until due.
type slowWriter struct {
	http.ResponseWriter
	due   time.Time
	slept bool
}

func (w *slowWriter) wait() {
	if !w.slept {
		w.slept = true
		time.Sleep(time.Until(w.due))
	}
}

func (w *slowWriter) WriteHeader(status int) {
	w.wait()
	w.ResponseWriter.WriteHeader(status)
}

func (w *slowWriter) Write(b []byte) (int, error) {
	w.wait()
	return w.ResponseWriter.Write(b)
}

// Hijack lets a cut connection close at once, as it would with no delay.
func (w *slowWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hj, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("the connection can't be hijacked")
	}
	return hj.Hijack()
}

// answerError answers err as a state refusal: a *wire.Error with the status
// wire.StatusOf gives its code, any other as a 500 with code internal.
func answerError(w http.ResponseWriter, err error) {
	var we *wire.Error
	if !errors.As(err, &we) {
		we = &wire.Error{Code: "internal", Message: err.Error()}
	}
	answer(w, wire.StatusOf(we.Code), we)
}

func answer(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// route splits a state API path into its scope and op.
func route(r *http.Request) (scope, wire.StateOp, bool) {
	rest, ok := strings.CutPrefix(r.URL.EscapedPath(), wire.StatePrefix)
	if !ok {
		return scope{}, "", false
	}
	parts := strings.SplitN(rest, "/", 3)
	if len(parts) != 3 {
		return scope{}, "", false
	}
	ws, err1 := url.PathUnescape(parts[0])
	tool, err2 := url.PathUnescape(parts[1])
	if err1 != nil || err2 != nil || ws == "" {
		return scope{}, "", false
	}
	return scope{workspace: ws, tool: wire.Tool(tool)}, wire.StateOp(parts[2]), true
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	if s.cutOff(w) {
		return
	}
	sc, op, ok := route(r)
	if r.Header.Get("X-Billet") != "1" {
		// billet's guard, in front of the state API, answers in its own shape.
		answer(w, http.StatusForbidden, map[string]string{"error": "missing X-Billet header"})
		return
	}
	if !ok || !sc.tool.Known() {
		answerError(w, &wire.Error{Code: wire.CodeNotFound, Message: "no such workspace or tool"})
		return
	}
	if r.Method != http.MethodPost {
		answer(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		return
	}
	s.mu.Lock()
	s.calls[op]++
	delay, caller := s.delay, s.as
	s.mu.Unlock()
	login, person := wire.PersonOf(sc.workspace)
	if caller == "" {
		caller = login
	}
	if person && caller != login {
		answerError(w, &wire.Error{Code: wire.CodeForbidden, Message: fmt.Sprintf("%s's collections are %s's alone", login, login)})
		return
	}
	if delay > 0 {
		w = &slowWriter{ResponseWriter: w, due: time.Now().Add(delay)}
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		answerError(w, err)
		return
	}
	st, err := s.store(r.Context(), sc)
	if err != nil {
		answerError(w, err)
		return
	}
	decode := func(v any) bool {
		if err := json.Unmarshal(body, v); err != nil {
			answerError(w, &wire.Error{Code: wire.CodeBadRequest, Message: err.Error()})
			return false
		}
		return true
	}
	ctx := r.Context()
	if person && (op == wire.OpChanges || op == wire.OpTicket) {
		// A collection that moved on answers its followers moved, so a
		// copy learns where it went; its other reads still answer. One
		// taking over answers busy until it has: its feed has nothing yet.
		if taking, err := st.TakingOver(ctx); err != nil || taking {
			if err == nil {
				err = &wire.Error{Code: wire.CodeBusy, Message: "taking the collection over"}
			}
			answerError(w, err)
			return
		}
		if c, moved, err := st.Moved(ctx); err != nil {
			answerError(w, err)
			return
		} else if moved {
			answerError(w, &wire.Error{Code: wire.CodeMoved, Where: c.Authority, Message: "the collection moved to " + c.Authority})
			return
		}
	}
	switch op {
	case wire.OpGet:
		var req wire.GetRequest
		if !decode(&req) {
			return
		}
		it, err := st.Get(ctx, req.Key)
		var resp wire.GetResponse
		switch {
		case errors.Is(err, &wire.Error{Code: wire.CodeNotFound}):
		case err != nil:
			answerError(w, err)
			return
		default:
			resp.Item = &it
		}
		s.mu.Lock()
		fn := s.onGet
		s.mu.Unlock()
		if fn != nil {
			fn(&resp)
		}
		answer(w, http.StatusOK, resp)
	case wire.OpQuery:
		var req wire.QueryRequest
		if !decode(&req) {
			return
		}
		resp, err := st.Query(ctx, req)
		if err != nil {
			answerError(w, err)
			return
		}
		answer(w, http.StatusOK, resp)
	case wire.OpWrite:
		var req wire.WriteRequest
		if !decode(&req) {
			return
		}
		var seq int64
		if person {
			if err := wire.CheckUnreserved(req); err != nil {
				answerError(w, err)
				return
			}
			seq, err = st.WriteAs(ctx, caller, req)
		} else {
			seq, err = st.Write(ctx, req)
		}
		if err != nil {
			answerError(w, err)
			return
		}
		s.mu.Lock()
		s.heads[sc] = max(s.heads[sc], seq)
		s.mu.Unlock()
		answer(w, http.StatusOK, wire.WriteResponse{Seq: seq})
	case wire.OpFilePut:
		var req wire.FilePutRequest
		if !decode(&req) {
			return
		}
		if err := checkUpload(req.Path, req.Size, req.SHA256); err != nil {
			answerError(w, err)
			return
		}
		sum, _ := hex.DecodeString(req.SHA256)
		link := s.link(fileLink{file: fileRef{sc, req.Path}, upload: true, size: req.Size, sha: req.SHA256})
		link.Header = map[string]string{checksumHeader: base64.StdEncoding.EncodeToString(sum)}
		answer(w, http.StatusOK, wire.FilePutResponse{Link: link})
	case wire.OpFileCommit:
		var req wire.FileCommitRequest
		if !decode(&req) {
			return
		}
		if err := checkUpload(req.Path, req.Size, req.SHA256); err != nil {
			answerError(w, err)
			return
		}
		s.mu.Lock()
		up, ok := s.uploaded[fileRef{sc, req.Path}]
		s.mu.Unlock()
		if !ok || int64(len(up.data)) != req.Size || up.sha != req.SHA256 {
			answerError(w, &wire.Error{Code: wire.CodeBadRequest, Message: fmt.Sprintf("no upload of %s with %d bytes and SHA-256 %s", req.Path, req.Size, req.SHA256)})
			return
		}
		var it wire.Item
		if person {
			it, err = st.PutFileAs(ctx, caller, req.Handoff, req.Path, up.data)
		} else {
			it, err = st.PutFile(ctx, req.Path, up.data)
		}
		if err != nil {
			answerError(w, err)
			return
		}
		s.mu.Lock()
		s.heads[sc] = max(s.heads[sc], it.Seq)
		s.mu.Unlock()
		answer(w, http.StatusOK, wire.FileCommitResponse{Item: it})
	case wire.OpFileGet:
		var req wire.FileGetRequest
		if !decode(&req) {
			return
		}
		_, it, err := st.GetFile(ctx, req.Path)
		if err != nil {
			answerError(w, err)
			return
		}
		answer(w, http.StatusOK, wire.FileGetResponse{Item: it, Link: s.link(fileLink{file: fileRef{sc, req.Path}})})
	case wire.OpChanges:
		var req wire.ChangesRequest
		if !decode(&req) {
			return
		}
		s.mu.Lock()
		fn := s.onChanges
		s.mu.Unlock()
		if fn != nil {
			if err := fn(req.After); err != nil {
				answerError(w, err)
				return
			}
		}
		if req.After == 0 {
			resp, err := s.snapshotPage(w, r, st, req.Page)
			if errors.Is(err, errCut) {
				return
			}
			if err != nil {
				answerError(w, err)
				return
			}
			answer(w, http.StatusOK, resp)
			return
		}
		s.mu.Lock()
		head, limit := s.heads[sc], s.pageBatches
		s.mu.Unlock()
		resp, err := changesPage(ctx, st, req.After, head, limit)
		if err != nil {
			answerError(w, err)
			return
		}
		answer(w, http.StatusOK, resp)
	case wire.OpTicket:
		s.mu.Lock()
		fn := s.onTicket
		s.mu.Unlock()
		if fn != nil {
			if err := fn(); err != nil {
				answerError(w, err)
				return
			}
		}
		b := make([]byte, 16)
		_, _ = rand.Read(b)
		tk := hex.EncodeToString(b)
		expires := time.Now().Add(wire.TicketTTL)
		s.mu.Lock()
		s.tickets[tk] = ticket{scope: sc, expires: expires}
		s.issued++
		s.mu.Unlock()
		answer(w, http.StatusOK, wire.TicketResponse{Ticket: tk, URL: "ws" + strings.TrimPrefix(s.URL, "http") + "/socket", Expires: expires})
	case wire.OpCollectionGet, wire.OpCollectionBegin, wire.OpCollectionImport, wire.OpCollectionDigest,
		wire.OpCollectionFinish, wire.OpCollectionTake, wire.OpCollectionAbort:
		if !person {
			answerError(w, &wire.Error{Code: wire.CodeNotFound, Message: "a workspace holds no collection"})
			return
		}
		s.collection(ctx, w, sc, st, op, decode)
	case wire.OpApprovalsList, wire.OpApprovalsAdd, wire.OpApprovalsRemove:
		if !person {
			answerError(w, &wire.Error{Code: wire.CodeNotFound, Message: "a workspace holds no approvals"})
			return
		}
		s.approvals(ctx, w, sc, st, caller, op, decode)
	case wire.OpPointerGet, wire.OpPointerSet:
		if !person {
			answerError(w, &wire.Error{Code: wire.CodeNotFound, Message: "a workspace holds no pointer"})
			return
		}
		s.pointer(w, sc, op, decode)
	default:
		answerError(w, &wire.Error{Code: wire.CodeNotFound, Message: "no such op " + string(op)})
	}
}

// collection answers a collection op on a person scope's store, as billet
// does: an import takes each printed file's bytes from what its upload link
// took, as files/commit does.
func (s *Server) collection(ctx context.Context, w http.ResponseWriter, sc scope, st *local.Store, op wire.StateOp, decode func(any) bool) {
	var c wire.Collection
	var err error
	switch op {
	case wire.OpCollectionGet:
		c, err = st.Collection(ctx)
	case wire.OpCollectionBegin:
		var req wire.CollectionBeginRequest
		if !decode(&req) {
			return
		}
		c, err = st.Begin(ctx, req)
	case wire.OpCollectionFinish:
		var req wire.CollectionFinishRequest
		if !decode(&req) {
			return
		}
		c, err = st.Finish(ctx, req)
		if err == nil {
			s.dropScope(sc) // its followers reconnect and are told where it went
		}
	case wire.OpCollectionTake:
		var req wire.CollectionTakeRequest
		if !decode(&req) {
			return
		}
		c, err = st.Take(ctx, req)
		if err == nil {
			// The staged copy is the scope's now: its changes are read
			// up to its head.
			head, herr := st.Head(ctx)
			if herr != nil {
				answerError(w, herr)
				return
			}
			s.mu.Lock()
			s.heads[sc] = max(s.heads[sc], head)
			s.mu.Unlock()
		}
	case wire.OpCollectionAbort:
		var req wire.CollectionAbortRequest
		if !decode(&req) {
			return
		}
		c, err = st.Abort(ctx, req)
	case wire.OpCollectionDigest:
		var req wire.CollectionDigestRequest
		if !decode(&req) {
			return
		}
		d, err := st.Digest(ctx, req)
		if err != nil {
			answerError(w, err)
			return
		}
		answer(w, http.StatusOK, wire.CollectionDigestResponse{Digest: d})
		return
	case wire.OpCollectionImport:
		var req wire.CollectionImportRequest
		if !decode(&req) {
			return
		}
		files := map[string][]byte{}
		s.mu.Lock()
		for _, it := range req.Items {
			if up, ok := s.uploaded[fileRef{sc, it.SK}]; ok && it.PK == wire.FilePartition {
				files[it.SK] = up.data
			}
		}
		s.mu.Unlock()
		if err := st.Import(ctx, req, files); err != nil {
			answerError(w, err)
			return
		}
		answer(w, http.StatusOK, wire.CollectionImportResponse{})
		return
	}
	if err != nil {
		answerError(w, err)
		return
	}
	answer(w, http.StatusOK, wire.CollectionResponse{Collection: c})
}

// approvals answers an approval op on a person scope's collection, as
// billet does: list only on the collection's authority, add and remove as
// writes by the caller at the handoff number they name.
func (s *Server) approvals(ctx context.Context, w http.ResponseWriter, sc scope, st *local.Store, caller string, op wire.StateOp, decode func(any) bool) {
	var err error
	switch op {
	case wire.OpApprovalsList:
		var c wire.Collection
		c, err = st.Collection(ctx)
		if err == nil && c.Authority != s.URL {
			err = &wire.Error{Code: wire.CodeMoved, Where: c.Authority, Message: "the collection is kept at " + c.Authority}
		}
	case wire.OpApprovalsAdd:
		var req wire.ApprovalAddRequest
		if !decode(&req) {
			return
		}
		if err = wire.CheckApproval(req.Billet, req.Key); err == nil {
			err = wire.CheckSubject(req.Subject)
		}
		if err == nil {
			k := wire.ApprovalKey(req.Billet)
			data, _ := json.Marshal(wire.Approval{Billet: k.SK, Key: req.Key, Subject: req.Subject, When: Clock(s.t).Now()})
			_, err = s.writeAs(ctx, sc, st, caller, wire.WriteRequest{Handoff: req.Handoff,
				Ops: []wire.Op{{Put: &wire.Item{Key: k, Data: data}}}})
		}
	case wire.OpApprovalsRemove:
		var req wire.ApprovalRemoveRequest
		if !decode(&req) {
			return
		}
		if _, err = wire.CanonicalAddress(req.Billet); err != nil {
			break
		}
		k := wire.ApprovalKey(req.Billet)
		_, err = s.writeAs(ctx, sc, st, caller, wire.WriteRequest{Handoff: req.Handoff, Ops: []wire.Op{{Delete: &k}}})
	}
	if err != nil {
		answerError(w, err)
		return
	}
	resp := wire.ApprovalsResponse{Approvals: []wire.Approval{}}
	q := wire.QueryRequest{PK: wire.ApprovalPartition, Limit: wire.MaxQueryLimit}
	for {
		page, err := st.Query(ctx, q)
		if err != nil {
			answerError(w, err)
			return
		}
		for _, it := range page.Items {
			var a wire.Approval
			if err := json.Unmarshal(it.Data, &a); err != nil {
				answerError(w, err)
				return
			}
			resp.Approvals = append(resp.Approvals, a)
		}
		if page.Next == "" {
			break
		}
		q.Page = page.Next
	}
	answer(w, http.StatusOK, resp)
}

// writeAs is a person scope's write by caller, with the scope's head kept.
func (s *Server) writeAs(ctx context.Context, sc scope, st *local.Store, caller string, req wire.WriteRequest) (int64, error) {
	seq, err := st.WriteAs(ctx, caller, req)
	if err == nil {
		s.mu.Lock()
		s.heads[sc] = max(s.heads[sc], seq)
		s.mu.Unlock()
	}
	return seq, err
}

// pointer answers pointer/get and pointer/set on a person scope (its
// Subject the scope's login, as this server knows its people), whether or
// not it holds a collection.
func (s *Server) pointer(w http.ResponseWriter, sc scope, op wire.StateOp, decode func(any) bool) {
	var resp wire.PointerResponse
	if op == wire.OpPointerSet {
		var req wire.PointerSetRequest
		if !decode(&req) {
			return
		}
		s.mu.Lock()
		if req.Where == "" {
			delete(s.pointers, sc)
		} else {
			login, _ := wire.PersonOf(sc.workspace)
			resp.Pointer = wire.Pointer{Where: req.Where, When: Clock(s.t).Now(), Subject: login}
			s.pointers[sc] = resp.Pointer
		}
		s.mu.Unlock()
		answer(w, http.StatusOK, resp)
		return
	}
	s.mu.Lock()
	p, ok := s.pointers[sc]
	s.mu.Unlock()
	if !ok {
		answerError(w, &wire.Error{Code: wire.CodeNotFound, Message: "no pointer here"})
		return
	}
	answer(w, http.StatusOK, wire.PointerResponse{Pointer: p})
}

// checksumHeader is the header an upload link's PUT carries: the bytes'
// SHA-256, base64, as S3 takes it.
const checksumHeader = "x-amz-checksum-sha256"

// checkUpload checks a files/put or files/commit request as billet does:
// the path, a size from 0 to wire.MaxFileBytes, and a lower-case hex
// SHA-256.
func checkUpload(path string, size int64, sha string) error {
	if err := wire.CheckFilePath(path); err != nil {
		return err
	}
	if size < 0 {
		return &wire.Error{Code: wire.CodeBadRequest, Message: fmt.Sprintf("a file of %d bytes", size)}
	}
	if size > wire.MaxFileBytes {
		return &wire.Error{Code: wire.CodeTooLarge, Message: fmt.Sprintf("a file of %d bytes, at most %d", size, wire.MaxFileBytes)}
	}
	if b, err := hex.DecodeString(sha); err != nil || len(b) != sha256.Size || strings.ToLower(sha) != sha {
		return &wire.Error{Code: wire.CodeBadRequest, Message: fmt.Sprintf("SHA-256 %q is not 64 lower-case hex digits", sha)}
	}
	return nil
}

// link keeps l under a new token for LinkTTL and answers its link.
func (s *Server) link(l fileLink) wire.FileLink {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.linkLocked(l)
}

// linkLocked is link, under s.mu.
func (s *Server) linkLocked(l fileLink) wire.FileLink {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	tk := hex.EncodeToString(b)
	l.expires = time.Now().Add(LinkTTL)
	s.links[tk] = l
	return wire.FileLink{URL: s.URL + linkPrefix + tk, Header: map[string]string{}, Expires: l.expires}
}

// linkRefused answers a link's request the way S3 refuses one: an XML
// error with its code.
func linkRefused(w http.ResponseWriter, status int, code, msg string) {
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, "<Error><Code>%s</Code><Message>%s</Message></Error>", code, msg)
}

// serveLink serves a file link: a PUT to an upload link of exactly the
// bytes it was made for, or a GET of a download link's committed bytes.
func (s *Server) serveLink(w http.ResponseWriter, r *http.Request) {
	if s.cutOff(w) {
		return
	}
	tk := strings.TrimPrefix(r.URL.Path, linkPrefix)
	s.mu.Lock()
	l, ok := s.links[tk]
	s.mu.Unlock()
	switch {
	case !ok:
		linkRefused(w, http.StatusForbidden, "AccessDenied", "no such link")
		return
	case time.Now().After(l.expires):
		linkRefused(w, http.StatusForbidden, "AccessDenied", "Request has expired")
		return
	case l.upload && r.Method != http.MethodPut, !l.upload && r.Method != http.MethodGet:
		linkRefused(w, http.StatusForbidden, "SignatureDoesNotMatch", "the link was signed for another method")
		return
	}
	if l.blob {
		s.mu.Lock()
		b, ok := s.uploaded[l.file]
		s.mu.Unlock()
		if !ok {
			linkRefused(w, http.StatusNotFound, "NoSuchKey", "no such blob")
			return
		}
		w.Header().Set("Content-Length", fmt.Sprint(len(b.data)))
		_, _ = w.Write(b.data)
		return
	}
	if !l.upload {
		s.mu.Lock()
		st := s.stores[l.file.scope]
		s.mu.Unlock()
		data, _, err := st.GetFile(r.Context(), l.file.path)
		if err != nil {
			linkRefused(w, http.StatusNotFound, "NoSuchKey", err.Error())
			return
		}
		w.Header().Set("Content-Length", fmt.Sprint(len(data)))
		_, _ = w.Write(data)
		return
	}
	sum, _ := hex.DecodeString(l.sha)
	if r.ContentLength != l.size {
		linkRefused(w, http.StatusForbidden, "SignatureDoesNotMatch", fmt.Sprintf("Content-Length %d, signed for %d", r.ContentLength, l.size))
		return
	}
	if r.Header.Get(checksumHeader) != base64.StdEncoding.EncodeToString(sum) {
		linkRefused(w, http.StatusForbidden, "SignatureDoesNotMatch", "the checksum header is not the one signed")
		return
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, l.size+1))
	if err != nil {
		linkRefused(w, http.StatusBadRequest, "IncompleteBody", err.Error())
		return
	}
	got := sha256.Sum256(data)
	if int64(len(data)) != l.size || hex.EncodeToString(got[:]) != l.sha {
		linkRefused(w, http.StatusBadRequest, "BadDigest", "The SHA256 you specified did not match the calculated checksum.")
		return
	}
	s.mu.Lock()
	s.uploaded[l.file] = fileBytes{data: data, sha: l.sha}
	s.mu.Unlock()
	w.WriteHeader(http.StatusOK)
}

// changesPage reads the batches after the cursor, at most limit of them and
// up to head (the newest sequence a write answered with when the call came),
// each whole, from the local store's feed.
func changesPage(ctx context.Context, st *local.Store, after, head int64, limit int) (wire.ChangesResponse, error) {
	resp := wire.ChangesResponse{Batches: []wire.Batch{}}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	f, err := st.Changes(ctx, after)
	if err != nil {
		return resp, err
	}
	defer func() { _ = f.Close() }()
	last := after
	for last < head && len(resp.Batches) < limit {
		b, ok := <-f.C()
		if !ok {
			return resp, fmt.Errorf("the backlog ended at %d before the head %d: %v", last, head, f.Err())
		}
		resp.Batches = append(resp.Batches, b)
		last = b.Seq
	}
	resp.More = last < head
	return resp, nil
}

// errCut: the request's connection was closed with no answer.
var errCut = errors.New("the connection was cut")

// snapshotPage answers one page of a snapshot: the first (page "") takes the
// local store's snapshot and keeps it under a new id; each page token is
// "<id>:<offset>". The last page names From: the sequence after the newest
// purged tombstone's, at least 1 and at most the snapshot's head (0 for a
// store with no write), as billet's oldest kept change less one, so the
// changes after it replay what the snapshot holds.
func (s *Server) snapshotPage(w http.ResponseWriter, r *http.Request, st *local.Store, page string) (wire.ChangesResponse, error) {
	resp := wire.ChangesResponse{Batches: []wire.Batch{}}
	ctx := r.Context()
	var id string
	var off int
	var snap *snapshot
	if page == "" {
		var err error
		if snap, err = takeSnapshot(ctx, st); err != nil {
			return resp, err
		}
		b := make([]byte, 8)
		_, _ = rand.Read(b)
		id = hex.EncodeToString(b)
	} else {
		var offs string
		var ok bool
		if id, offs, ok = strings.Cut(page, ":"); ok {
			_, err := fmt.Sscan(offs, &off)
			ok = err == nil && off > 0
		}
		s.mu.Lock()
		snap = s.snaps[id]
		s.mu.Unlock()
		if !ok || snap == nil || off > len(snap.changes) {
			return resp, &wire.Error{Code: wire.CodeBadRequest, Message: "no such snapshot page " + page}
		}
	}
	s.mu.Lock()
	n := s.snapItems
	cut := s.dropAtPage > 0 && s.dropAtPage == off/max(n, 1)+1
	if cut {
		s.dropAtPage = 0
	}
	if page == "" && !cut {
		s.snapStarts++
		s.snaps[id] = snap
	}
	s.mu.Unlock()
	if cut {
		s.DropSockets()
		if hj, ok := w.(http.Hijacker); ok {
			if conn, _, err := hj.Hijack(); err == nil {
				_ = conn.Close()
				return resp, errCut
			}
		}
		return resp, errors.New("the connection was cut")
	}
	end := min(off+n, len(snap.changes))
	resp.Batches = append(resp.Batches, wire.Batch{Snapshot: true, Changes: snap.changes[off:end]})
	if end < len(snap.changes) {
		resp.More, resp.Page = true, fmt.Sprintf("%s:%d", id, end)
		return resp, nil
	}
	resp.From = snap.from
	s.mu.Lock()
	delete(s.snaps, id)
	s.mu.Unlock()
	return resp, nil
}

// takeSnapshot reads the local store's snapshot and works out its From.
func takeSnapshot(ctx context.Context, st *local.Store) (*snapshot, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	f, err := st.Changes(ctx, 0)
	if err != nil {
		return nil, err
	}
	b, ok := <-f.C()
	_ = f.Close()
	if !ok {
		return nil, fmt.Errorf("the local store gave no snapshot: %v", f.Err())
	}
	snap := &snapshot{changes: b.Changes}
	if b.Seq == 0 {
		return snap, nil
	}
	// The local store answers changes after 1 with reload, From its newest
	// purged tombstone, when that is past 1.
	snap.from = 1
	g, err := st.Changes(ctx, 1)
	var we *wire.Error
	switch {
	case err == nil:
		_ = g.Close()
	case errors.As(err, &we) && we.Code == wire.CodeReload:
		snap.from = max(1, min(we.From, b.Seq))
	default:
		return nil, err
	}
	return snap, nil
}

// serveSocket opens a websocket with a ticket, once. The socket joins the
// fan-out before the handshake answers, so a write the client's catch-up
// read can't see is pushed to it.
func (s *Server) serveSocket(w http.ResponseWriter, r *http.Request) {
	if s.cutOff(w) {
		return
	}
	tk := r.URL.Query().Get(wire.TicketParam)
	s.mu.Lock()
	t, ok := s.tickets[tk]
	delete(s.tickets, tk)
	s.mu.Unlock()
	if !ok || time.Now().After(t.expires) {
		answerError(w, &wire.Error{Code: wire.CodeForbidden, Message: "no such ticket, or it was used or expired"})
		return
	}
	so := &socket{scope: t.scope, out: make(chan wire.Push, 1024), done: make(chan struct{})}
	s.mu.Lock()
	s.sockets[so] = struct{}{}
	s.mu.Unlock()
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		s.mu.Lock()
		if _, open := s.sockets[so]; open {
			delete(s.sockets, so)
			close(so.done)
		}
		s.mu.Unlock()
		return
	}
	s.mu.Lock()
	so.conn = conn
	_, open := s.sockets[so]
	s.mu.Unlock()
	if !open {
		_ = conn.CloseNow()
		return
	}
	ctx, cancel := context.WithCancel(s.ctx)
	defer cancel()
	// However the socket ends (a failed write, a failed read, a drop), it
	// leaves the list, so DropSockets never counts a dead one.
	defer func() {
		s.mu.Lock()
		if _, open := s.sockets[so]; open {
			delete(s.sockets, so)
			close(so.done)
		}
		s.mu.Unlock()
		_ = conn.CloseNow()
	}()
	go func() {
		defer cancel()
		for {
			_, msg, err := conn.Read(ctx)
			if err != nil {
				return
			}
			var frame struct {
				Type string `json:"type"`
			}
			if json.Unmarshal(msg, &frame) == nil && frame.Type == "ping" {
				s.mu.Lock()
				s.pings++
				if _, open := s.sockets[so]; open && !s.silent {
					s.queue(so, wire.Push{Type: wire.PushPong})
				}
				s.mu.Unlock()
			}
		}
	}()
	for {
		select {
		case p := <-so.out:
			b, _ := json.Marshal(p)
			if err := conn.Write(ctx, websocket.MessageText, b); err != nil {
				return
			}
		case <-so.done:
			return
		case <-ctx.Done():
			return
		}
	}
}
