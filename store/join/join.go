// Package join opens a shared-state tool's store where the machine's join
// setting says (billet.JoinSetting): the local database when the machine
// hasn't joined billet, or billet's workspace when it has. It also carries
// the two copies behind joining and ejecting: on a tool's first joined open
// its local database is copied into billet and kept aside, and while the
// machine ejects, the items the tool says are yours are copied out into a
// fresh local database.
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
	"slices"
	"time"

	"github.com/subaud-tools/tools-common/store"
	"github.com/subaud-tools/tools-common/store/billet"
	"github.com/subaud-tools/tools-common/store/local"
	"github.com/subaud-tools/tools-common/store/wire"
)

// Options configures Open. Each zero value is its default.
type Options struct {
	// Owns is the tool's rule for what is yours: while the machine ejects,
	// the items it says yes to are copied into the fresh local database.
	// Needed only then.
	Owns func(wire.Item) bool
	// Local configures the local backend; Billet the billet backend.
	Local  local.Options
	Billet billet.StoreOptions
	// Auth is the person's sign-in; nil reads session.json as billet does.
	Auth *billet.Auth
	// Now dates a database kept aside; nil is time.Now.
	Now func() time.Time
}

// Open is tool's store on this machine. Not joined, it is the local
// database at localPath. Joined, it is the billet backend for the setting's
// workspace, signed as the person signed in to its deployment or, on a
// workspace machine, through billet-agent's socket; a local database still
// at localPath is first copied in, printed files with their bytes and
// commits (each item or file only if billet has none at its key, so an
// import cut off is finished by the next open), and then renamed aside to
// <localPath>.joined-<YYYY-MM-DD>, never deleted. While the machine ejects
// and tool is still to copy, the items opts.Owns says are yours (a printed
// file by its pointer item) are copied into a fresh local database at
// localPath, refused if one is there already; billet's copy stays.
func Open(ctx context.Context, tool wire.Tool, localPath string, opts Options) (store.Store, error) {
	j, joined, err := billet.LoadJoin()
	if err != nil {
		return nil, err
	}
	if !joined || (j.Ejecting && !slices.Contains(j.ToCopy, tool)) {
		return local.Open(ctx, localPath, tool, opts.Local)
	}
	remote, err := openBillet(ctx, j, tool, opts)
	if err != nil {
		return nil, err
	}
	if j.Ejecting {
		err := eject(ctx, remote, tool, localPath, opts)
		_ = remote.Close()
		if err != nil {
			return nil, err
		}
		if err := billet.DoneEjecting(tool); err != nil {
			return nil, err
		}
		return local.Open(ctx, localPath, tool, opts.Local)
	}
	if err := importLocal(ctx, remote, tool, localPath, opts); err != nil {
		_ = remote.Close()
		return nil, err
	}
	return remote, nil
}

func openBillet(ctx context.Context, j billet.JoinSetting, tool wire.Tool, opts Options) (*billet.Store, error) {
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

// importLocal copies the local database at localPath, if there is one, into
// remote, then renames it aside.
func importLocal(ctx context.Context, remote *billet.Store, tool wire.Tool, localPath string, opts Options) error {
	if ok, err := exists(localPath); err != nil || !ok {
		return err
	}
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

// eject copies the items opts.Owns says are yours from remote into a fresh
// local database at localPath: written beside it first, then moved into
// place, so a copy cut off leaves nothing at localPath.
func eject(ctx context.Context, remote *billet.Store, tool wire.Tool, localPath string, opts Options) error {
	if ok, err := exists(localPath); err != nil {
		return err
	} else if ok {
		return fmt.Errorf("a local database is already at %s: billet won't overwrite it; move it away and start %s again to copy your items out of billet", localPath, tool)
	}
	if opts.Owns == nil {
		return fmt.Errorf("%s gave no rule for which of its items are yours, so it can't leave billet", tool)
	}
	tmp := localPath + ".ejecting"
	for _, suffix := range sqliteFiles {
		if err := os.Remove(tmp + suffix); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	dst, err := local.Open(ctx, tmp, tool, opts.Local)
	if err != nil {
		return err
	}
	w := &copier{ctx: ctx, src: remote, dst: dst}
	err = remote.Each(ctx, func(it wire.Item) error {
		if !opts.Owns(it) {
			return nil
		}
		return w.add(it)
	})
	if err == nil {
		err = w.finish()
	}
	if cerr := dst.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("copy your %s items out of billet: %w", tool, err)
	}
	return moveDB(tmp, localPath)
}

// moveDB renames the database at from, and the files SQLite keeps beside
// it, to to.
func moveDB(from, to string) error {
	for _, suffix := range sqliteFiles {
		if err := os.Rename(from+suffix, to+suffix); err != nil && (suffix == "" || !errors.Is(err, fs.ErrNotExist)) {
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
