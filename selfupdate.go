package tools

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	neturl "net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/subaud-tools/tools-common/receipt"
)

// SelfUpdate updates the running binary to the newest finished version, the
// one the site's latest names: SelfUpdateFrom("latest", out, errw).
func (a *App) SelfUpdate(out, errw io.Writer) (updated bool, newVersion string, err error) {
	return a.SelfUpdateFrom("latest", out, errw)
}

// SelfUpdateFrom implements the /dl family download contract. pointer is the
// site's file that names the version to take: "latest", the newest finished
// version, or "early", the newest version of either sort, an rc included.
//
//  1. GET <dlHost>/dl/<Name>/<pointer> → one version, X.Y.Z or X.Y.Z-rc.N
//     (leading "v" tolerated). No other pointer is asked for.
//  2. If it equals the current version, or is older than it (receipt.Older:
//     an rc or a local build ahead of the version named) → (false, version,
//     nil): nothing is downloaded and nothing replaced, so an old release
//     offered as the newest rolls nobody back. A build whose version does not
//     parse, such as a dev build, is never newer and goes on to update.
//  3. Otherwise download <base>/<asset> and <base>/<asset>.sha256 where
//     asset = "<Name>_<goos>_<goarch>.tar.gz" and
//     base  = <dlHost>/dl/<Name>/<version>.
//  4. Fail-closed sha256 verify against the sidecar's first field.
//  5. Download <asset>.receipt and <asset>.receipt.sig; the receipt must be
//     signed by a key the family trusts and name this tool, this version,
//     this asset and its sha256 (receipt.Check).
//  6. Extract the binary from the tar.gz (receipt.Extract: only a regular,
//     non-empty file named exactly <Name>) and stage it beside the running
//     binary (.<Name>.new.<pid>).
//  7. On macOS, the staged file must be signed by the family's Developer ID
//     (receipt.CheckSigner).
//  8. Atomically replace the running binary (rename the staged file).
//
// A failure of 5, 6 or 7 is an error starting "update refused: " that names
// the check; the running binary is untouched. Nothing skips a check: no flag,
// environment variable or config. The sidecar check (4) is kept though the
// receipt covers it: it costs one small request and has always been there.
//
// A gated tool fetches each file through a signed link the access service
// gives this machine's token (auth.Link, asked for Config.Product), instead
// of from <dlHost>/dl.
func (a *App) SelfUpdateFrom(pointer string, out, errw io.Writer) (updated bool, newVersion string, err error) {
	version, err := a.fetchPointer(pointer)
	if err != nil {
		return false, "", err
	}
	current := strings.TrimPrefix(a.version.Number, "v")
	if version == current || receipt.Older(version, current) {
		return false, version, nil
	}

	asset := fmt.Sprintf("%s_%s_%s.tar.gz", a.name, runtime.GOOS, runtime.GOARCH)
	base := a.name + "/" + version

	assetBytes, err := a.fetch(base + "/" + asset)
	if err != nil {
		return false, "", err
	}
	sumBytes, err := a.fetch(base + "/" + asset + ".sha256")
	if err != nil {
		return false, "", err
	}

	want := strings.ToLower(firstField(string(sumBytes)))
	got := sha256.Sum256(assetBytes)
	if want == "" || hex.EncodeToString(got[:]) != want {
		return false, "", fmt.Errorf("update refused: the checksum of %s does not match its .sha256 file", asset)
	}

	receiptBytes, err := a.fetch(base + "/" + asset + ".receipt")
	if err != nil {
		return false, "", fmt.Errorf("update refused: no receipt for %s: %w", asset, err)
	}
	sigBytes, err := a.fetch(base + "/" + asset + ".receipt.sig")
	if err != nil {
		return false, "", fmt.Errorf("update refused: no receipt signature for %s: %w", asset, err)
	}
	if err := a.checkReceipt(receiptBytes, sigBytes, assetBytes, a.name, version, asset); err != nil {
		return false, "", fmt.Errorf("update refused: %w", err)
	}

	binBytes, err := receipt.Extract(assetBytes, a.name)
	if err != nil {
		return false, "", fmt.Errorf("update refused: %w", err)
	}

	exe, err := a.exePath()
	if err != nil {
		return false, "", err
	}
	if resolved, rerr := filepath.EvalSymlinks(exe); rerr == nil {
		exe = resolved
	}
	if err := stageAndRename(exe, a.name, binBytes, a.checkSigner); err != nil {
		return false, "", err
	}
	return true, version, nil
}

// fetchPointer returns the version the site's pointer file names.
func (a *App) fetchPointer(pointer string) (string, error) {
	body, err := a.fetch(a.name + "/" + pointer)
	var se *statusError
	if !a.gated && errors.As(err, &se) && (se.code == http.StatusForbidden || se.code == http.StatusNotFound) {
		// A gated site's /dl refuses an unsigned request with 403 or 404; a 404
		// is also a release missing from an open site, so say only what we saw.
		return "", fmt.Errorf("%s refused the download (HTTP %d): install %s again with `curl -fsSL https://%s/install.sh | sh`; it signs this machine in if it needs to",
			a.domain, se.code, a.name, a.domain)
	}
	if err != nil {
		return "", err
	}
	return strings.TrimPrefix(strings.TrimSpace(string(body)), "v"), nil
}

// fetch downloads path under /dl: through a signed link for a gated tool,
// else from <dlHost>/dl/<path>.
func (a *App) fetch(path string) ([]byte, error) {
	if !a.gated {
		return a.download(a.dlHost + "/dl/" + path)
	}
	link, err := a.auth.Link(context.Background(), a.product, path)
	if err != nil {
		return nil, err
	}
	return a.download(link)
}

func (a *App) download(url string) ([]byte, error) {
	// A signed link's query is its signature: name the file without it.
	file := strings.SplitN(url, "?", 2)[0]
	resp, err := a.client.Get(url)
	if err != nil {
		var ue *neturl.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, fmt.Errorf("GET %s: %w", file, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, &statusError{file: file, code: resp.StatusCode, status: resp.Status}
	}
	return io.ReadAll(resp.Body)
}

// statusError is a download answered with a status other than 200.
type statusError struct {
	file   string
	code   int
	status string
}

func (e *statusError) Error() string { return fmt.Sprintf("GET %s: %s", e.file, e.status) }

// noticeMax caps how much of a site's notice update prints.
const noticeMax = 2048

// PrintNotice prints the tool site's notice (<dlHost>/notice.txt, ungated)
// to errw, trimmed and cut to noticeMax bytes. A site with no notice, an
// error or an empty body prints nothing. The built-in update calls it after
// its own output; a tool that replaces update calls it the same way.
func (a *App) PrintNotice(errw io.Writer) {
	c := *a.client
	c.Timeout = time.Second
	resp, err := c.Get(a.dlHost + "/notice.txt")
	if err != nil {
		return
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, noticeMax+1024))
	if err != nil {
		return
	}
	text := strings.TrimSpace(string(body))
	if len(text) > noticeMax {
		text = strings.TrimSpace(strings.ToValidUTF8(text[:noticeMax], ""))
	}
	if text != "" {
		_, _ = fmt.Fprintln(errw, text)
	}
}

// firstField returns the first whitespace-delimited field of a shasum sidecar
// line ("<hex>  <name>").
func firstField(s string) string {
	fields := strings.Fields(strings.TrimSpace(s))
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

// stageAndRename writes data to .<bin>.new.<pid> beside final (0755), has
// checkSigner pass the staged file, then atomically renames it onto final, so
// a running process keeps its inode. A refused file is removed.
func stageAndRename(final, bin string, data []byte, checkSigner func(path string) error) error {
	dir := filepath.Dir(final)
	staged := filepath.Join(dir, fmt.Sprintf(".%s.new.%d", bin, os.Getpid()))
	if err := os.WriteFile(staged, data, 0o755); err != nil {
		_ = os.Remove(staged)
		return err
	}
	// WriteFile respects umask; force mode explicitly.
	if err := os.Chmod(staged, 0o755); err != nil {
		_ = os.Remove(staged)
		return err
	}
	if err := checkSigner(staged); err != nil {
		_ = os.Remove(staged)
		return fmt.Errorf("update refused: %w", err)
	}
	if err := os.Rename(staged, final); err != nil {
		_ = os.Remove(staged)
		return err
	}
	return nil
}
