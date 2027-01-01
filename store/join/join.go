// Package join opens a shared-state tool's store where the machine's joins
// say (billet.Joins): for a folder in a join, a local copy of that join's
// billet workspace (store/localcopy) at the join's own path, which reads
// from the copy and writes to billet; for a folder in no join, or a machine
// that has joined none, the plain local database. It also carries joining
// and ejecting: on a tool's first open in a join, the local database's
// items that belong to the join's folder are copied into billet and taken
// out of it, the whole database kept aside first; while a join ejects, the
// tool's copy of it is brought into the plain local database and set aside.
//
// It is its own package, not store's, because both backends import store.
package join

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/subaud-tools/tools-common/sqlitedb"
	"github.com/subaud-tools/tools-common/store"
	"github.com/subaud-tools/tools-common/store/billet"
	"github.com/subaud-tools/tools-common/store/local"
	"github.com/subaud-tools/tools-common/store/localcopy"
	"github.com/subaud-tools/tools-common/store/wire"
)

// Options configures Open. Each zero value is its default.
type Options struct {
	// Folder is the folder the store is for: Open opens the store of the
	// join whose folder holds it (billet.Joins.For), or the plain local
	// database when no join does. "" is the machine's only join, or the
	// plain local database when it has joined none; with several joins,
	// "" is refused.
	Folder string
	// Plain opens the plain local database at localPath whatever the
	// joins: a tool that serves every workspace opens it beside a store
	// per join. Folder is then ignored.
	Plain bool
	// Belongs says whether item of the plain local database belongs to a
	// join's folder (the join's Folder, as join.json has it): on the
	// join's first open, and the first after its folder changed, the items it picks, printed files' pointers too,
	// are copied into billet and taken out of the local database. nil
	// brings none.
	Belongs func(item wire.Item, folder string) bool
	// Progress, when set, is called with how many items the copy's first
	// fill has applied, as it goes, so a tool can show how far it has got.
	Progress func(items int)
	// Wait is how long Open waits for a store that another process of the
	// tool holds, such as one still stopping after an update. Zero refuses at
	// once. Each lock Open takes has the whole of it, and a store this process
	// holds itself is waited for too.
	Wait time.Duration
	// Local configures the local backend; Billet the billet backend.
	Local  local.Options
	Billet billet.StoreOptions
	// Auth is the person's sign-in; nil reads session.json as billet does.
	Auth *billet.Auth
	// Now dates a database kept aside; nil is time.Now.
	Now func() time.Time
	// Logf, when set, gets the lines of the join's copy as it follows
	// billet (localcopy.Options.Logf, which it hands on to the billet Store
	// it follows); nil writes nothing.
	Logf func(format string, args ...any)
}

// Open is tool's store on this machine for opts.Folder. In no join (or
// with opts.Plain), it is the plain local database at localPath. In a join,
// it is a copy of the tool's state in the join's workspace
// (store/localcopy) at <dir of localPath>/<address>/<workspace>.db (each
// one path segment, the address without its scheme), following billet as
// the person signed in to its deployment or, on a workspace machine,
// through billet-agent's socket; it reads from the copy and writes to
// billet.
//
// A copy at localPath that follows a join, where tools-common kept the
// one join's copy before a machine could join several, moves to that
// join's path the first time either opens; one whose join's path is taken
// already is set aside. A copy at localPath that follows no current join
// is refused, naming its workspace, never opened as the plain database.
//
// On a join's first open with opts.Belongs, and again on the first open
// after its folder changed (the folder last brought in is kept beside the
// copy, <copy>.folder), the items of the plain local database at localPath
// that opts.Belongs picks for the join's folder are copied into billet, printed files with their bytes and
// commits (each only if billet has none at its key, so an import cut off
// is finished by the next open); then the whole database is kept aside as
// <localPath>.joined-<YYYY-MM-DD>, never deleted, and those items are
// deleted from it. It stays at localPath, in use for folders in no join;
// a store another connection has open there doesn't hear of the deletes.
// A plain database already at the join's path (a copy kept by an eject)
// is copied into billet whole and renamed aside, as joining did before.
// Then the copy is filled from billet, and Open returns only once it holds
// billet's state (opts.Progress reports how far it has got). A copy that
// follows this workspace opens at once and catches up behind.
//
// While a join ejects and tool is still to copy, the tool's copy (filled
// first when there is none) is brought into the plain local database at
// localPath, every item and printed file only where it has none at that
// key, the copy is set aside, and the tool comes off the list; Open then
// returns the plain database. A merge cut off is done again on the next
// open, since the tool stays on the list until it finishes. A tool off the
// list (done, or never joined) opens the plain database for the join's
// folder. Billet's copy stays, and every other join is untouched. A local
// database at the join's path that was never imported is refused. When the
// plain database is held already (by this process, say, for folders in no
// join), opening an ejecting join's folder fails with an error matching
// ErrEjected: the process should use the plain store it has.
//
// The store holds the lock of the path it opened, <path>.lock, until it is
// closed: a second open of the same store on this machine, in this process
// or another, is refused with "<tool> is already running on this machine"
// once opts.Wait has passed (at once when it is zero),
// so no two processes import or eject at once. A copy per join and the
// plain database each have their own lock, so one process can hold them
// all. A process should open its stores one after another, not at once: a
// join's first open takes localPath's lock for a moment to move a copy from
// the old single path, and an open of the plain database at that moment is
// refused as already running.
func Open(ctx context.Context, tool wire.Tool, localPath string, opts Options) (store.Store, error) {
	var path string
	var unlock func()
	var js billet.Joins
	var j billet.Join
	var joined, ejecting, ejected bool
	// The joins are read again under the lock: they name the path to lock,
	// and a change between the two reads opens the path they name now. An
	// eject done under the copy's lock reads them again, to open the plain
	// database.
	for tries := 0; ; tries++ {
		var err error
		if js, j, joined, ejecting, err = pick(tool, opts); err != nil {
			if unlock != nil {
				unlock()
			}
			return nil, err
		}
		at := localPath
		if joined {
			at = copyPath(localPath, j)
		}
		if unlock != nil && at == path && joined && j.Ejecting {
			err := eject(ctx, j, tool, localPath, at, opts)
			unlock()
			unlock, path = nil, ""
			if err != nil {
				return nil, err
			}
			ejected = true
			continue
		}
		if unlock != nil && at == path {
			break
		}
		if unlock != nil {
			unlock()
			if tries > 3 {
				return nil, errors.New("billet's join setting kept changing while opening the store: try again")
			}
		}
		path = at
		if unlock, err = lockTool(ctx, tool, path, opts.Wait); err != nil {
			if ejecting || ejected {
				return nil, fmt.Errorf("%w: %w", ErrEjected, err)
			}
			return nil, err
		}
	}
	st, err := open(ctx, tool, localPath, js, j, joined, opts)
	if err != nil {
		unlock()
		return nil, err
	}
	return &held{Store: st, unlock: unlock}, nil
}

// ErrEjected matches Open's error for an ejecting join's folder whose
// plain local database is held already: its state is in that database.
var ErrEjected = errors.New("the folder's billet workspace is ejecting, and its state is in the plain local database")

// pick reads the machine's joins and picks the one opts open for tool:
// false for the plain local database, with ejecting when that is because
// the folder's join is ejecting and tool is off its list.
func pick(tool wire.Tool, opts Options) (js billet.Joins, j billet.Join, joined, ejecting bool, err error) {
	if js, err = billet.LoadJoins(); err != nil {
		return nil, billet.Join{}, false, false, err
	}
	switch {
	case opts.Plain:
		return js, billet.Join{}, false, false, nil
	case opts.Folder != "":
		j, joined = js.For(opts.Folder)
	case len(js) == 0:
		return js, billet.Join{}, false, false, nil
	case len(js) == 1:
		j, joined = js[0], true
	default:
		return js, billet.Join{}, false, false, several(js)
	}
	if joined && j.Ejecting && !slices.Contains(j.ToCopy, tool) {
		return js, billet.Join{}, false, true, nil
	}
	return js, j, joined, false, nil
}

// several refuses an open with no folder on a machine with several joins.
func several(js billet.Joins) error {
	names := make([]string, len(js))
	for i, j := range js {
		names[i] = j.Workspace
	}
	return fmt.Errorf("this machine follows several billet workspaces (%s): name the folder to open the store of", strings.Join(names, ", "))
}

// copyPath is where a tool whose local database is localPath keeps its
// copy of j's workspace: <dir>/<address>/<workspace>.db.
func copyPath(localPath string, j billet.Join) string {
	return filepath.Join(filepath.Dir(localPath), segment(j.Address), segment(j.Workspace)+".db")
}

// segment is s as one safe path segment: an address without its scheme or
// trailing slash, every byte but a letter, digit, dot, hyphen or
// underscore as an underscore, and never "", "." or "..".
func segment(s string) string {
	for _, scheme := range []string{"https://", "http://"} {
		s = strings.TrimPrefix(s, scheme)
	}
	s = strings.TrimRight(s, "/")
	b := []byte(s)
	for i, c := range b {
		if !safeByte(c) {
			b[i] = '_'
		}
	}
	if s = string(b); s == "" || s == "." || s == ".." {
		s = "_" + s
	}
	return s
}

// safeByte says c may stand in a path segment as it is.
func safeByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '-' || c == '_'
}

// open is Open under the lock of the path it opens, with the joins js
// read under it and the join j they picked (none when not joined).
func open(ctx context.Context, tool wire.Tool, localPath string, js billet.Joins, j billet.Join, joined bool, opts Options) (store.Store, error) {
	if !joined {
		if err := clearOldCopy(ctx, tool, localPath, js, opts); err != nil {
			return nil, err
		}
		return local.Open(ctx, localPath, tool, opts.Local)
	}
	cp := copyPath(localPath, j)
	follow := local.Follow{Address: j.Address, Workspace: j.Workspace}
	moveOldCopy(ctx, tool, localPath, cp, follow, opts)
	if err := recordJoined(j, tool); err != nil {
		return nil, err
	}
	at, err := inspect(ctx, tool, cp, opts)
	if err != nil {
		return nil, err
	}
	remote, err := openBillet(ctx, j, tool, opts)
	if err != nil {
		return nil, err
	}
	switch {
	case at.plain:
		err = importLocal(ctx, remote, tool, cp, opts)
	case at.copy && !at.follows(follow):
		err = setAside(cp, opts)
	}
	if err == nil && opts.Belongs != nil && broughtFor(cp) != j.Folder {
		if err = bringIn(ctx, remote, tool, localPath, j.Folder, opts); err == nil {
			err = os.WriteFile(cp+folderSuffix, []byte(j.Folder), 0o600)
		}
	}
	if err != nil {
		_ = remote.Close()
		return nil, err
	}
	return fill(ctx, tool, cp, remote, follow, opts)
}

// folderSuffix names the file beside a join's copy that holds the folder
// whose items were last brought in from the plain database.
const folderSuffix = ".folder"

// broughtFor is the folder the plain database's items were last brought
// in for, beside the copy at cp; "" when none.
func broughtFor(cp string) string {
	b, err := os.ReadFile(cp + folderSuffix) //nolint:gosec // G304: beside the tool's own copy
	if err != nil {
		return ""
	}
	return string(b)
}

// moveOldCopy moves a copy at localPath that follows f to the join's path
// cp, when nothing is at cp yet and localPath is free: a store open at
// localPath, here or in another process, leaves it where it is.
func moveOldCopy(ctx context.Context, tool wire.Tool, localPath, cp string, f local.Follow, opts Options) {
	if ok, err := exists(cp); err != nil || ok {
		return
	}
	if ok, err := exists(localPath); err != nil || !ok {
		return
	}
	unlock, err := lockTool(ctx, tool, localPath, opts.Wait)
	if err != nil {
		return
	}
	defer unlock()
	if at, err := inspect(ctx, tool, localPath, opts); err != nil || !at.follows(f) {
		return
	}
	if err := os.MkdirAll(filepath.Dir(cp), 0o700); err != nil {
		return
	}
	_ = moveDB(localPath, cp)
}

// clearOldCopy, before the plain local database at localPath opens, moves
// a copy there that follows one of js to that join's path, or sets it
// aside when that path is taken, and refuses one that follows no join, so
// a copy is never opened as the plain database.
func clearOldCopy(ctx context.Context, tool wire.Tool, localPath string, js billet.Joins, opts Options) error {
	if ok, err := exists(localPath); err != nil || !ok {
		return err
	}
	at, err := inspect(ctx, tool, localPath, opts)
	if err != nil || !at.copy {
		return err
	}
	for _, j := range js {
		if !at.follows(local.Follow{Address: j.Address, Workspace: j.Workspace}) {
			continue
		}
		cp := copyPath(localPath, j)
		if ok, err := exists(cp); err != nil {
			return err
		} else if ok {
			return setAside(localPath, opts)
		}
		if err := os.MkdirAll(filepath.Dir(cp), 0o700); err != nil {
			return err
		}
		return moveDB(localPath, cp)
	}
	return fmt.Errorf("%s is a copy of billet workspace %s (%s), which this machine follows no longer: it won't open as %s's local database, since what %s wrote there would never reach billet; join %s again, or move %s aside", localPath, at.record.Workspace, at.record.Address, tool, tool, at.record.Workspace, localPath)
}

// bringIn copies into remote the items of the plain local database at
// localPath that opts.Belongs picks for folder, keeps the whole database
// aside, then deletes those items from it, each only if it hasn't changed
// since it was read. Nothing happens with no Belongs, no plain database
// there, or nothing that belongs.
func bringIn(ctx context.Context, remote *billet.Store, tool wire.Tool, localPath, folder string, opts Options) error {
	if opts.Belongs == nil {
		return nil
	}
	if ok, err := exists(localPath); err != nil || !ok {
		return err
	}
	src, err := local.Open(ctx, localPath, tool, opts.Local)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()
	if _, isCopy, err := src.Follow(ctx); err != nil || isCopy {
		return err
	}
	var mine []wire.Item
	if err := src.Each(ctx, func(it wire.Item) error {
		if opts.Belongs(it, folder) {
			mine = append(mine, it)
		}
		return nil
	}); err != nil {
		return err
	}
	if len(mine) == 0 {
		return nil
	}
	w := &copier{ctx: ctx, src: src, dst: remote, absent: true}
	for _, it := range mine {
		if err := w.add(it); err != nil {
			return fmt.Errorf("copy %s's items in %s into billet: %w", localPath, folder, err)
		}
	}
	if err := w.finish(); err != nil {
		return fmt.Errorf("copy %s's items in %s into billet: %w", localPath, folder, err)
	}
	if err := keepAside(ctx, localPath, opts); err != nil {
		return fmt.Errorf("keep %s aside: %w", localPath, err)
	}
	if err := deleteItems(ctx, src, mine); err != nil {
		return fmt.Errorf("take the items in %s out of %s: %w", folder, localPath, err)
	}
	return nil
}

// deleteItems deletes items from st in writes as large as wire allows,
// each only at the sequence it was read at: one written since stays.
func deleteItems(ctx context.Context, st store.Store, items []wire.Item) error {
	op := func(it wire.Item) wire.Op {
		k := it.Key
		return wire.Op{Delete: &k, If: &wire.Condition{Seq: it.Seq}}
	}
	for chunk := range slices.Chunk(items, wire.MaxWriteItems) {
		ops := make([]wire.Op, len(chunk))
		for i, it := range chunk {
			ops[i] = op(it)
		}
		_, err := st.Write(ctx, wire.WriteRequest{Ops: ops})
		if !errors.Is(err, store.ErrConditionFailed) {
			if err != nil {
				return err
			}
			continue
		}
		for _, it := range chunk {
			if _, err := st.Write(ctx, wire.WriteRequest{Ops: []wire.Op{op(it)}}); err != nil && !errors.Is(err, store.ErrConditionFailed) {
				return err
			}
		}
	}
	return nil
}

// found is what is at the tool's path: a plain local database, or a copy
// of billet's state with its follow record.
type found struct {
	plain, copy bool
	record      local.Follow
}

// follows says the copy follows f's workspace and holds its state.
func (a found) follows(f local.Follow) bool {
	return a.copy && a.record.Address == f.Address && a.record.Workspace == f.Workspace
}

// inspect reads what database, if any, is at localPath.
func inspect(ctx context.Context, tool wire.Tool, localPath string, opts Options) (found, error) {
	if ok, err := exists(localPath); err != nil || !ok {
		return found{}, err
	}
	st, err := local.Open(ctx, localPath, tool, opts.Local)
	if err != nil {
		return found{}, err
	}
	defer func() { _ = st.Close() }()
	f, ok, err := st.Follow(ctx)
	if err != nil {
		return found{}, err
	}
	return found{plain: !ok, copy: ok, record: f}, nil
}

// fill opens the copy at localPath, following f through remote, and waits
// until it holds billet's state. A copy that never filled is removed, so a
// failed first fill leaves nothing at the path.
func fill(ctx context.Context, tool wire.Tool, localPath string, remote *billet.Store, f local.Follow, opts Options) (*localcopy.Store, error) {
	c, err := localcopy.Open(ctx, localPath, tool, remote, f, localcopy.Options{Local: opts.Local, Logf: opts.Logf})
	if err != nil {
		_ = remote.Close()
		return nil, err
	}
	if err := c.Fill(ctx, opts.Progress); err != nil {
		_ = c.Close()
		if cur, _ := inspect(ctx, tool, localPath, opts); cur.copy && !cur.record.Filled {
			_ = removeDB(localPath)
		}
		return nil, fmt.Errorf("fill this machine's copy of %s's state from billet: %w", tool, err)
	}
	return c, nil
}

// errUnchanged tells ChangeJoins to write nothing.
var errUnchanged = errors.New("join setting unchanged")

// recordJoined adds tool to its join's Joined list, under the setting's
// lock, before anything of the tool's lands in billet, so an eject waits
// on it. A tool already on the list writes nothing; so does a join that
// changed since j was read (left or now ejecting), which is billet's to
// settle.
func recordJoined(j billet.Join, tool wire.Tool) error {
	if slices.Contains(j.Joined, tool) {
		return nil
	}
	err := billet.ChangeJoins(func(js *billet.Joins) error {
		i := slices.IndexFunc(*js, func(c billet.Join) bool { return c.Address == j.Address && c.Workspace == j.Workspace })
		if i < 0 {
			return errUnchanged
		}
		cur := &(*js)[i]
		if cur.Ejecting || slices.Contains(cur.Joined, tool) {
			return errUnchanged
		}
		cur.Joined = append(cur.Joined, tool)
		return nil
	})
	if errors.Is(err, errUnchanged) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("record %s in billet's join setting: %w", tool, err)
	}
	return nil
}

// held is a store that holds its path's lock until Close.
type held struct {
	store.Store
	once   sync.Once
	unlock func()
}

func (h *held) Close() error {
	err := h.Store.Close()
	h.once.Do(h.unlock)
	return err
}

// lockEvery is how often lockTool tries a held lock again.
const lockEvery = 100 * time.Millisecond

// lockTool takes the lock of a store's path, <localPath>.lock, waiting up to
// wait for one that is held.
func lockTool(ctx context.Context, tool wire.Tool, localPath string, wait time.Duration) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(localPath), 0o700); err != nil {
		return nil, err
	}
	path := localPath + ".lock"
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600) //nolint:gosec // G304: the tool's own lock beside its database
	if err != nil {
		return nil, err
	}
	until := time.Now().Add(wait)
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if !errors.Is(err, syscall.EWOULDBLOCK) || !time.Now().Before(until) {
			break
		}
		select {
		case <-ctx.Done():
			_ = f.Close()
			return nil, ctx.Err()
		case <-time.After(lockEvery):
		}
	}
	if err != nil {
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, fmt.Errorf("%s is already running on this machine (%s is held): stop it first", tool, path)
		}
		return nil, fmt.Errorf("lock %s: %w", path, err)
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, nil
}

func openBillet(ctx context.Context, j billet.Join, tool wire.Tool, opts Options) (*billet.Store, error) {
	var c *billet.Client
	if j.Agent != "" {
		c = billet.ViaAgent(j.Agent)
	} else {
		auth := opts.Auth
		if auth == nil {
			auth = &billet.Auth{}
		}
		p, err := auth.Person(ctx, j.Address)
		if err != nil {
			return nil, err
		}
		c = p
	}
	return billet.Open(c, j.Workspace, tool, opts.Billet)
}

// exists says whether a file is at path.
func exists(path string) (bool, error) {
	_, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// sqliteFiles are a database's own file and the two SQLite keeps beside it.
var sqliteFiles = []string{"", "-wal", "-shm"}

// importLocal copies the local database at localPath into remote, then
// renames it aside.
func importLocal(ctx context.Context, remote *billet.Store, tool wire.Tool, localPath string, opts Options) error {
	src, err := local.Open(ctx, localPath, tool, opts.Local)
	if err != nil {
		return err
	}
	w := &copier{ctx: ctx, src: src, dst: remote, absent: true}
	err = src.Each(ctx, w.add)
	if err == nil {
		err = w.finish()
	}
	if cerr := src.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("copy %s into billet: %w", localPath, err)
	}
	return setAside(localPath, opts)
}

// setAside renames the database at localPath to its aside name.
func setAside(localPath string, opts Options) error {
	aside, err := asideName(localPath, opts)
	if err != nil {
		return err
	}
	return moveDB(localPath, aside)
}

// keepAside copies the database at localPath, which may be in use, whole
// to its aside name, mode 0600, as one consistent file (SQLite's VACUUM
// INTO), leaving it where it is.
func keepAside(ctx context.Context, localPath string, opts Options) error {
	aside, err := asideName(localPath, opts)
	if err != nil {
		return err
	}
	// An empty file is what VACUUM INTO may write into: made first, with
	// O_EXCL, so the copy is private and never replaces one.
	f, err := os.OpenFile(aside, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) //nolint:gosec // G304: beside the tool's own database
	if err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	db, err := sqlitedb.Open(ctx, localPath, sqlitedb.Options{Migrations: local.Migrations})
	if err != nil {
		_ = os.Remove(aside)
		return err
	}
	_, err = db.ExecContext(ctx, "VACUUM INTO ?", aside)
	if cerr := db.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(aside)
	}
	return err
}

// asideName is <localPath>.joined-<YYYY-MM-DD>, or .2, .3, ... when that
// is taken.
func asideName(localPath string, opts Options) (string, error) {
	now := time.Now
	if opts.Now != nil {
		now = opts.Now
	}
	aside := localPath + ".joined-" + now().Format("2006-01-02")
	for n := 2; ; n++ {
		ok, err := exists(aside)
		if err != nil {
			return "", err
		}
		if !ok {
			return aside, nil
		}
		aside = fmt.Sprintf("%s.joined-%s.%d", localPath, now().Format("2006-01-02"), n)
	}
}

// eject brings the tool's copy of j's workspace at cp into the plain local
// database at localPath, under cp's lock: a copy that follows this
// workspace and holds its state is used as it is, with no call to billet;
// otherwise (none, one never filled, or one of another workspace, set
// aside) a copy is filled first. A local database at cp that was never
// imported is refused. Each item and printed file goes only where the
// plain database has none at its key; then the copy is set aside and the
// tool comes off the eject's list.
func eject(ctx context.Context, j billet.Join, tool wire.Tool, localPath, cp string, opts Options) error {
	follow := local.Follow{Address: j.Address, Workspace: j.Workspace}
	moveOldCopy(ctx, tool, localPath, cp, follow, opts)
	if ok, err := exists(cp); err != nil {
		return err
	} else if !ok {
		for _, suffix := range sqliteFiles[1:] {
			if ok, err := exists(cp + suffix); err != nil {
				return err
			} else if ok {
				return neverImported(cp+suffix, tool)
			}
		}
	}
	at, err := inspect(ctx, tool, cp, opts)
	if err != nil {
		return err
	}
	if at.plain {
		return neverImported(cp, tool)
	}
	if !at.follows(follow) || !at.record.Filled {
		if at.copy && !at.follows(follow) {
			if err := setAside(cp, opts); err != nil {
				return err
			}
		}
		remote, err := openBillet(ctx, j, tool, opts)
		if err != nil {
			return err
		}
		c, err := fill(ctx, tool, cp, remote, follow, opts)
		if err != nil {
			return fmt.Errorf("keep your %s state on this machine: %w", tool, err)
		}
		if err := c.Close(); err != nil {
			return err
		}
	}
	if err := mergeInto(ctx, tool, cp, localPath, opts); err != nil {
		return fmt.Errorf("bring your %s state in %s into %s: %w", tool, j.Workspace, localPath, err)
	}
	if err := setAside(cp, opts); err != nil {
		return err
	}
	if err := os.Remove(cp + folderSuffix); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return billet.DoneEjecting(j.Workspace, tool)
}

// mergeInto copies every item and printed file of the copy at cp into the
// plain local database at localPath, each only where it has none at that
// key. A copy at localPath (one the move from the old path left there) is
// refused: the state never goes into another workspace's copy.
func mergeInto(ctx context.Context, tool wire.Tool, cp, localPath string, opts Options) error {
	if at, err := inspect(ctx, tool, localPath, opts); err != nil {
		return err
	} else if at.copy {
		return fmt.Errorf("%s is a copy of billet's %s, not a local database", localPath, at.record.Workspace)
	}
	src, err := local.Open(ctx, cp, tool, opts.Local)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()
	dst, err := local.Open(ctx, localPath, tool, opts.Local)
	if err != nil {
		return err
	}
	w := &copier{ctx: ctx, src: src, dst: dst, absent: true}
	err = src.Each(ctx, w.add)
	if err == nil {
		err = w.finish()
	}
	if cerr := dst.Close(); err == nil {
		err = cerr
	}
	return err
}

func neverImported(path string, tool wire.Tool) error {
	return fmt.Errorf("%s is already on this machine and was never imported into billet: %s won't write billet's copy over it, so it keeps its state in billet for now", path, tool)
}

// removeDB removes the database at path and the files SQLite keeps beside
// it.
func removeDB(path string) error {
	for _, suffix := range sqliteFiles {
		if err := os.Remove(path + suffix); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// moveDB moves the database at from, and the files SQLite keeps beside it,
// to to, never replacing a file: each is linked at its new name, which
// fails when one is there, and only once all are linked are the old names
// removed. A failed link undoes the links made before it.
func moveDB(from, to string) error {
	var linked []string
	for _, suffix := range sqliteFiles {
		err := os.Link(from+suffix, to+suffix)
		if errors.Is(err, fs.ErrNotExist) && suffix != "" {
			if _, serr := os.Lstat(from + suffix); errors.Is(serr, fs.ErrNotExist) {
				continue
			}
		}
		if err != nil {
			for _, l := range linked {
				_ = os.Remove(l)
			}
			return err
		}
		linked = append(linked, to+suffix)
	}
	for _, suffix := range sqliteFiles {
		if err := os.Remove(from + suffix); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// copier writes items from src into dst in writes as large as wire's
// limits allow, and printed files with their bytes. With absent, each item
// or file is written only if dst has none at its key: a write refused for
// one already there is sent again an item at a time, skipping those.
type copier struct {
	ctx      context.Context
	src, dst store.Store
	absent   bool
	ops      []wire.Op
	size     int
	files    []wire.Item // pointer items, copied by finish
}

func (c *copier) add(it wire.Item) error {
	// A printed file's pointer comes with its bytes, through the file
	// calls, once the plain items are written.
	if it.PK == wire.FilePartition {
		c.files = append(c.files, it)
		return nil
	}
	put := wire.Item{Key: it.Key, Index1: it.Index1, Index2: it.Index2, Data: it.Data}
	op := wire.Op{Put: &put}
	if c.absent {
		op.If = &wire.Condition{Absent: true}
	}
	if len(c.ops) == wire.MaxWriteItems || c.size+len(it.Data) > wire.MaxWriteData {
		if err := c.flush(); err != nil {
			return err
		}
	}
	c.ops = append(c.ops, op)
	c.size += len(it.Data)
	return nil
}

func (c *copier) flush() error {
	ops := c.ops
	c.ops, c.size = nil, 0
	if len(ops) == 0 {
		return nil
	}
	_, err := c.dst.Write(c.ctx, wire.WriteRequest{Ops: ops})
	if !c.absent || !errors.Is(err, store.ErrConditionFailed) {
		return err
	}
	for _, op := range ops {
		if _, err := c.dst.Write(c.ctx, wire.WriteRequest{Ops: []wire.Op{op}}); err != nil && !errors.Is(err, store.ErrConditionFailed) {
			return err
		}
	}
	return nil
}

// finish writes what is left of the plain items, then copies each printed
// file: its bytes through GetFile and PutFile, then its pointer's commit,
// and the pointer's index keys, with a write conditional on the put's
// sequence. A pointer whose bytes are gone is skipped.
func (c *copier) finish() error {
	if err := c.flush(); err != nil {
		return err
	}
	for _, ptr := range c.files {
		if c.absent {
			_, err := c.dst.Get(c.ctx, ptr.Key)
			if err == nil {
				continue
			}
			if !errors.Is(err, store.ErrNotFound) {
				return err
			}
		}
		data, from, err := c.src.GetFile(c.ctx, ptr.SK)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return fmt.Errorf("read the printed file %s: %w", ptr.SK, err)
		}
		put, err := c.dst.PutFile(c.ctx, ptr.SK, data)
		if err != nil {
			return fmt.Errorf("copy the printed file %s: %w", ptr.SK, err)
		}
		var was, now wire.FilePointer
		if json.Unmarshal(from.Data, &was) != nil || json.Unmarshal(put.Data, &now) != nil {
			continue
		}
		if was.Commit == "" && from.Index1 == nil && from.Index2 == nil {
			continue
		}
		now.Commit = was.Commit
		b, err := json.Marshal(now)
		if err != nil {
			return err
		}
		item := wire.Item{Key: put.Key, Index1: from.Index1, Index2: from.Index2, Data: b}
		if _, err := c.dst.Write(c.ctx, wire.WriteRequest{Ops: []wire.Op{{Put: &item, If: &wire.Condition{Seq: put.Seq}}}}); err != nil && !errors.Is(err, store.ErrConditionFailed) {
			return fmt.Errorf("keep the printed file %s's commit: %w", ptr.SK, err)
		}
	}
	return nil
}
