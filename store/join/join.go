// Package join opens a shared-state tool's store where the machine's join
// setting says (billet.Join): the local database when the machine
// hasn't joined billet, or, when it has, a local copy of billet's workspace
// (store/localcopy) at the same path, which reads from the copy and writes
// to billet. It also carries joining and ejecting: on a tool's first joined
// open its local database is copied into billet and kept aside, and while
// the machine ejects, the tool's copy is kept as its local database.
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
	"sync"
	"syscall"
	"time"

	"github.com/subaud-tools/tools-common/store"
	"github.com/subaud-tools/tools-common/store/billet"
	"github.com/subaud-tools/tools-common/store/local"
	"github.com/subaud-tools/tools-common/store/localcopy"
	"github.com/subaud-tools/tools-common/store/wire"
)

// Options configures Open. Each zero value is its default.
type Options struct {
	// Progress, when set, is called with how many items the copy's first
	// fill has applied, as it goes, so a tool can show how far it has got.
	Progress func(items int)
	// Local configures the local backend; Billet the billet backend.
	Local  local.Options
	Billet billet.StoreOptions
	// Auth is the person's sign-in; nil reads session.json as billet does.
	Auth *billet.Auth
	// Now dates a database kept aside; nil is time.Now.
	Now func() time.Time
}

// Open is tool's store on this machine. Not joined, it is the local
// database at localPath. Joined, it is a copy of the tool's state in the
// setting's workspace (store/localcopy) at localPath, following billet as
// the person signed in to its deployment or, on a workspace machine,
// through billet-agent's socket; it reads from the copy and writes to
// billet.
//
// On the first joined open, a local database at localPath is first copied
// into billet, printed files with their bytes and commits (each item or
// file only if billet has none at its key, so an import cut off is
// finished by the next open), and renamed aside to
// <localPath>.joined-<YYYY-MM-DD>, never deleted; then the copy is filled
// from billet, and Open returns only once it holds billet's state
// (opts.Progress reports how far it has got). A copy that follows this
// workspace opens at once and catches up behind; one that follows another
// address or workspace is set aside the same way and a fresh one filled.
//
// While the machine ejects and tool is still to copy, the tool's copy is
// kept as its local database: filled first when there is none, then its
// follow record cleared, so local writes number on from billet's last
// sequence. Billet's copy stays. A local database at localPath that was
// never imported is refused.
//
// The store holds the tool's lock, <localPath>.lock, until it is closed: a
// second open of the tool on this machine, in this process or another, is
// refused with "<tool> is already running on this machine", so no two
// processes import or eject at once and none keeps writing to a database
// being imported.
func Open(ctx context.Context, tool wire.Tool, localPath string, opts Options) (store.Store, error) {
	unlock, err := lockTool(tool, localPath)
	if err != nil {
		return nil, err
	}
	st, err := open(ctx, tool, localPath, opts)
	if err != nil {
		unlock()
		return nil, err
	}
	return &held{Store: st, unlock: unlock}, nil
}

// open is Open under the tool's lock, the setting read under it.
func open(ctx context.Context, tool wire.Tool, localPath string, opts Options) (store.Store, error) {
	js, err := billet.LoadJoins()
	if err != nil {
		return nil, err
	}
	if len(js) > 1 {
		return nil, fmt.Errorf("this machine follows %d billet workspaces", len(js))
	}
	joined := len(js) == 1
	var j billet.Join
	if joined {
		j = js[0]
	}
	if !joined || (j.Ejecting && !slices.Contains(j.ToCopy, tool)) {
		return local.Open(ctx, localPath, tool, opts.Local)
	}
	follow := local.Follow{Address: j.Address, Workspace: j.Workspace}
	if j.Ejecting {
		return eject(ctx, j, tool, localPath, follow, opts)
	}
	if err := recordJoined(j, tool); err != nil {
		return nil, err
	}
	at, err := inspect(ctx, tool, localPath, opts)
	if err != nil {
		return nil, err
	}
	remote, err := openBillet(ctx, j, tool, opts)
	if err != nil {
		return nil, err
	}
	switch {
	case at.plain:
		err = importLocal(ctx, remote, tool, localPath, opts)
	case at.copy && !at.follows(follow):
		err = setAside(localPath, opts)
	}
	if err != nil {
		_ = remote.Close()
		return nil, err
	}
	return fill(ctx, tool, localPath, remote, follow, opts)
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
	c, err := localcopy.Open(ctx, localPath, tool, remote, f, localcopy.Options{Local: opts.Local})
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

// recordJoined adds tool to the setting's Joined list, under the setting's
// lock, before anything of the tool's lands in billet, so an eject waits
// on it. A tool already on the list writes nothing; so does a setting that
// changed since j was read (left, joined elsewhere, or now ejecting), which
// is billet's to settle.
func recordJoined(j billet.Join, tool wire.Tool) error {
	if slices.Contains(j.Joined, tool) {
		return nil
	}
	err := billet.ChangeJoins(func(js *billet.Joins) error {
		i := slices.IndexFunc(*js, func(c billet.Join) bool { return c.Workspace == j.Workspace })
		if i < 0 {
			return errUnchanged
		}
		cur := &(*js)[i]
		if cur.Ejecting || cur.Address != j.Address || cur.Workspace != j.Workspace || slices.Contains(cur.Joined, tool) {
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

// held is a store that holds its tool's lock until Close.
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

// lockTool takes the tool's lock, <localPath>.lock, without waiting.
func lockTool(tool wire.Tool, localPath string) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(localPath), 0o700); err != nil {
		return nil, err
	}
	path := localPath + ".lock"
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600) //nolint:gosec // G304: the tool's own lock beside its database
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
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

// setAside renames the database at localPath to
// <localPath>.joined-<YYYY-MM-DD>, or .2, .3, ... when that is taken.
func setAside(localPath string, opts Options) error {
	now := time.Now
	if opts.Now != nil {
		now = opts.Now
	}
	aside := localPath + ".joined-" + now().Format("2006-01-02")
	for n := 2; ; n++ {
		ok, err := exists(aside)
		if err != nil {
			return err
		}
		if !ok {
			break
		}
		aside = fmt.Sprintf("%s.joined-%s.%d", localPath, now().Format("2006-01-02"), n)
	}
	return moveDB(localPath, aside)
}

// eject keeps the tool's copy of billet's state at localPath as its local
// database: a copy that follows this workspace and holds its state is kept
// as it is, with no call to billet; otherwise (none, one never filled, or
// one of another workspace, set aside) a copy is filled first. A local
// database that was never imported is refused. Once the tool is off the
// eject's list, the copy's follow record is cleared.
func eject(ctx context.Context, j billet.Join, tool wire.Tool, localPath string, follow local.Follow, opts Options) (store.Store, error) {
	if ok, err := exists(localPath); err != nil {
		return nil, err
	} else if !ok {
		for _, suffix := range sqliteFiles[1:] {
			if ok, err := exists(localPath + suffix); err != nil {
				return nil, err
			} else if ok {
				return nil, neverImported(localPath+suffix, tool)
			}
		}
	}
	at, err := inspect(ctx, tool, localPath, opts)
	if err != nil {
		return nil, err
	}
	if at.plain {
		return nil, neverImported(localPath, tool)
	}
	if !at.follows(follow) || !at.record.Filled {
		if at.copy && !at.follows(follow) {
			if err := setAside(localPath, opts); err != nil {
				return nil, err
			}
		}
		remote, err := openBillet(ctx, j, tool, opts)
		if err != nil {
			return nil, err
		}
		c, err := fill(ctx, tool, localPath, remote, follow, opts)
		if err != nil {
			return nil, fmt.Errorf("keep your %s state on this machine: %w", tool, err)
		}
		if err := c.Close(); err != nil {
			return nil, err
		}
	}
	if err := billet.DoneEjecting(j.Workspace, tool); err != nil {
		return nil, err
	}
	st, err := local.Open(ctx, localPath, tool, opts.Local)
	if err != nil {
		return nil, err
	}
	if err := st.ClearFollow(ctx); err != nil {
		_ = st.Close()
		return nil, err
	}
	return st, nil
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
