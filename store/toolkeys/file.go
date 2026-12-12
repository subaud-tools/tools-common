package toolkeys

// creel's keys on this computer: one file, keys.env in creel's config
// folder, in creel's .env line format (NAME=value, one layer of matching
// quotes stripped on read) and written with creel's atomic upsert, 0600 in a
// 0700 folder.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	tools "github.com/subaud-tools/tools-common"
)

// keysPath is creel's keys on this computer.
func keysPath() string { return filepath.Join(tools.ConfigDir("creel"), "keys.env") }

// fileError is an error from reading or writing keys.env: its path and the
// system's reason, never the file's contents.
func fileError(verb, path string, err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		err = pe.Err
	}
	return fmt.Errorf("could not %s creel's keys on this computer (%s): %w", verb, path, err)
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
		return fmt.Errorf("could not save %s: a key is one line, not empty", name)
	}
	if len(value) > maxSecret {
		return fmt.Errorf("could not save %s: a key is at most %d bytes", name, maxSecret)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fileError("write", path, err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return fileError("write", path, err)
	}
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

// atomicWrite writes content to a temp file next to path (created 0600) and
// renames it over path. A temp file a killed write left behind holds a whole
// keys file, so it is removed first.
func atomicWrite(path, content string) error {
	dir := filepath.Dir(path)
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			if n := e.Name(); strings.HasPrefix(n, ".creel-") && strings.HasSuffix(n, ".tmp") {
				_ = os.Remove(filepath.Join(dir, n))
			}
		}
	}
	tmp, err := os.CreateTemp(dir, ".creel-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func(e error) error {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return e
	}
	if err := tmp.Chmod(0o600); err != nil {
		return cleanup(err)
	}
	if _, err := tmp.WriteString(content); err != nil {
		return cleanup(err)
	}
	if err := tmp.Sync(); err != nil {
		return cleanup(err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return os.Rename(tmpName, path)
}
