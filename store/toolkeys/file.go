package toolkeys

// creel's keys on this computer: one file, keys.env in creel's config
// folder, in creel's .env line format (NAME=value, one layer of matching
// quotes stripped on read) and written with creel's atomic upsert, 0600 in a
// 0700 folder, under a flock on keys.env.lock. A line's trailing \r (a file
// saved with CRLF endings) is not part of its value.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	tools "github.com/subaud-tools/tools-common"
)

// keysPath is creel's keys on this computer.
func keysPath() string { return filepath.Join(tools.ConfigDir("creel"), "keys.env") }

// rename is os.Rename; tests make it fail.
var rename = os.Rename

// fileError is an error from reading or writing keys.env: its path and the
// system's reason, never the file's contents.
func fileError(verb, path string, err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		err = pe.Err
	}
	return fmt.Errorf("could not %s creel's secrets on this device (%s): %w", verb, path, err)
}

// readFile is name's value in the keys file at path: ok false when the file
// or the line isn't there.
func readFile(path, name string) (string, bool, error) {
	b, err := os.ReadFile(path) //nolint:gosec // G304: creel's own keys file
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fileError("read", path, err)
	}
	prefix := name + "="
	for _, ln := range strings.Split(string(b), "\n") {
		ln = strings.TrimSuffix(ln, "\r")
		if strings.HasPrefix(ln, prefix) {
			return unquote(strings.TrimPrefix(ln, prefix)), true, nil
		}
	}
	return "", false, nil
}

// unquote strips one layer of matching surrounding single or double quotes.
func unquote(s string) string {
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			return s[1 : len(s)-1]
		}
	}
	return s
}

// writeFile sets name=value in the keys file at path: a "name=" line is
// replaced in place, else the pair is appended; every other line is kept.
func writeFile(path, name, value string) error {
	if value == "" || strings.ContainsAny(value, "\r\n") {
		return fmt.Errorf("could not save %s: a secret is one line, not empty", name)
	}
	if len(value) > maxSecret {
		return fmt.Errorf("could not save %s: a secret is at most %d bytes", name, maxSecret)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fileError("write", path, err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return fileError("write", path, err)
	}
	unlock, err := lockKeys(path)
	if err != nil {
		return fileError("write", path, err)
	}
	defer unlock()
	b, err := os.ReadFile(path) //nolint:gosec // G304: creel's own keys file
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fileError("write", path, err)
	}
	var lines []string
	replaced := false
	if err == nil {
		content := string(b)
		raw := strings.Split(content, "\n")
		// A trailing newline yields a final empty element; drop it so a write
		// doesn't grow a blank line. Join re-adds the terminator.
		if strings.HasSuffix(content, "\n") && len(raw) > 0 && raw[len(raw)-1] == "" {
			raw = raw[:len(raw)-1]
		}
		prefix := name + "="
		for _, ln := range raw {
			if !replaced && strings.HasPrefix(ln, prefix) {
				lines = append(lines, name+"="+value)
				replaced = true
			} else {
				lines = append(lines, ln)
			}
		}
	}
	if !replaced {
		lines = append(lines, name+"="+value)
	}
	if err := atomicWrite(path, strings.Join(lines, "\n")+"\n"); err != nil {
		return fileError("write", path, err)
	}
	return nil
}

// removeFile drops name's line from the keys file at path, under the same
// lock and atomic write as writeFile; every other line is kept. false when
// the file or the line isn't there (and then nothing is written).
func removeFile(path, name string) (bool, error) {
	if _, err := os.Stat(filepath.Dir(path)); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	unlock, err := lockKeys(path)
	if err != nil {
		return false, fileError("write", path, err)
	}
	defer unlock()
	b, err := os.ReadFile(path) //nolint:gosec // G304: creel's own keys file
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fileError("write", path, err)
	}
	content := string(b)
	raw := strings.Split(content, "\n")
	if strings.HasSuffix(content, "\n") && len(raw) > 0 && raw[len(raw)-1] == "" {
		raw = raw[:len(raw)-1]
	}
	prefix := name + "="
	lines := make([]string, 0, len(raw))
	removed := false
	for _, ln := range raw {
		if strings.HasPrefix(ln, prefix) {
			removed = true
			continue
		}
		lines = append(lines, ln)
	}
	if !removed {
		return false, nil
	}
	out := ""
	if len(lines) > 0 {
		out = strings.Join(lines, "\n") + "\n"
	}
	if err := atomicWrite(path, out); err != nil {
		return false, fileError("write", path, err)
	}
	return true, nil
}

// lockKeys takes an exclusive flock on keys.env.lock beside path (0600, in
// creel's 0700 folder), held by the caller across read, update and rename so
// concurrent writers, in this process or another, never lose an update.
func lockKeys(path string) (func(), error) {
	f, err := os.OpenFile(path+".lock", os.O_RDWR|os.O_CREATE, 0o600) //nolint:gosec // G304: creel's own lock file
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil { //nolint:gosec // G115: a file descriptor fits an int
		_ = f.Close()
		return nil, err
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN) //nolint:gosec // G115: a file descriptor fits an int
		_ = f.Close()
	}, nil
}

// atomicWrite writes content to a temp file of this writer's own next to
// path (created 0600) and renames it over path. The temp file holds every
// key, so it is removed on every path that doesn't rename it; another
// writer's temp file is never touched.
func atomicWrite(path, content string) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".creel-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	renamed := false
	defer func() {
		_ = tmp.Close()
		if !renamed {
			_ = os.Remove(tmpName)
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		return err
	}
	if _, err := tmp.WriteString(content); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := rename(tmpName, path); err != nil {
		return err
	}
	renamed = true
	return nil
}
