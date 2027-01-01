package localweb

import (
	"compress/gzip"
	"net/http"
	"strings"
)

// Compress sends next's answers to GET gzipped when the request takes gzip:
// those with status 200 whose Content-Type is text, JavaScript, JSON or SVG and
// which have no Content-Encoding yet. Every other answer passes as it is. The
// whole answer is compressed, so a Range header is dropped from a request that
// takes gzip. It holds back what is written until there is enough to send, so
// it is not for event streams.
func Compress(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || !takesGzip(r.Header) {
			next.ServeHTTP(w, r)
			return
		}
		if r.Header.Get("Range") != "" {
			r = r.Clone(r.Context())
			r.Header.Del("Range")
		}
		c := &compressor{ResponseWriter: w}
		next.ServeHTTP(c, r)
		// Not deferred: after a panic the answer stays cut off, and the browser
		// sees that it is.
		if c.gz != nil {
			_ = c.gz.Close()
		}
	})
}

// takesGzip says whether a request's Accept-Encoding holds gzip, and doesn't
// refuse it with q=0.
func takesGzip(h http.Header) bool {
	for part := range strings.SplitSeq(strings.Join(h.Values("Accept-Encoding"), ","), ",") {
		name, q, _ := strings.Cut(part, ";")
		if strings.EqualFold(strings.TrimSpace(name), "gzip") {
			q = strings.ReplaceAll(strings.ToLower(q), " ", "")
			return !strings.HasPrefix(q, "q=0") || strings.Trim(q, "q=0.") != ""
		}
	}
	return false
}

// compressible says whether an answer of this Content-Type gets smaller.
func compressible(contentType string) bool {
	kind, _, _ := strings.Cut(contentType, ";")
	kind = strings.ToLower(strings.TrimSpace(kind))
	switch kind {
	case "application/javascript", "application/json", "image/svg+xml":
		return true
	}
	return strings.HasPrefix(kind, "text/")
}

// compressor decides at the answer's status whether to compress what follows;
// gz is set once it does.
type compressor struct {
	http.ResponseWriter
	decided bool
	gz      *gzip.Writer
}

func (c *compressor) WriteHeader(status int) {
	h := c.Header()
	if !c.decided && status == http.StatusOK && h.Get("Content-Encoding") == "" && compressible(h.Get("Content-Type")) {
		h.Set("Content-Encoding", "gzip")
		h.Add("Vary", "Accept-Encoding")
		h.Del("Content-Length")
		c.gz = gzip.NewWriter(c.ResponseWriter)
	}
	c.decided = c.decided || status >= http.StatusOK // a 1xx comes before the answer
	c.ResponseWriter.WriteHeader(status)
}

func (c *compressor) Write(b []byte) (int, error) {
	if !c.decided {
		c.WriteHeader(http.StatusOK)
	}
	if c.gz != nil {
		return c.gz.Write(b)
	}
	return c.ResponseWriter.Write(b)
}
