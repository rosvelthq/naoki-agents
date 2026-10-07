package previewagent

import (
	"bytes"
	"io"
	"strings"
)

// sniffLimit bounds how much of the document is held back while looking for
// <head>; past it the tag goes in at the best point seen so far.
const sniffLimit = 8 << 10

// injector streams the body through, splicing the tag in once. It holds
// back at most sniffLimit bytes, and only until the insertion point
// is known: right after <head ...>, else after <html ...> / <!doctype ...>
// (never before a doctype, which would drop the page into quirks mode), else
// at the very start.
type injector struct {
	src     io.ReadCloser
	tag     []byte
	buf     []byte
	out     []byte // pending output (prefix + tag + rest of buf)
	decided bool
	srcErr  error
}

func newInjector(src io.ReadCloser, tag []byte) *injector {
	return &injector{src: src, tag: tag}
}

func (a *injector) Read(p []byte) (int, error) {
	for !a.decided {
		if at, ok := insertionPoint(a.buf, a.srcErr != nil || len(a.buf) >= sniffLimit); ok {
			a.out = make([]byte, 0, len(a.buf)+len(a.tag))
			a.out = append(a.out, a.buf[:at]...)
			a.out = append(a.out, a.tag...)
			a.out = append(a.out, a.buf[at:]...)
			a.buf = nil
			a.decided = true
			break
		}
		chunk := make([]byte, 4096)
		n, err := a.src.Read(chunk)
		a.buf = append(a.buf, chunk[:n]...)
		if err != nil {
			a.srcErr = err
		}
	}
	if len(a.out) > 0 {
		n := copy(p, a.out)
		a.out = a.out[n:]
		return n, nil
	}
	if a.srcErr != nil {
		return 0, a.srcErr
	}
	return a.src.Read(p)
}

func (a *injector) Close() error { return a.src.Close() }

// insertionPoint scans the document prologue. It returns (offset, true)
// once the offset is certain: right after a complete <head ...> tag, or at the
// best safe point when something else starts (text, <body>, any other tag) or
// when final is set (EOF or sniff limit). It returns false while the prologue
// may still continue in data not read yet.
func insertionPoint(b []byte, final bool) (int, bool) {
	safe := 0
	i := 0
	if bytes.HasPrefix(b, []byte("\xef\xbb\xbf")) {
		i = 3
		safe = 3
	}
	for {
		for i < len(b) && isHTMLSpace(b[i]) {
			i++
		}
		if i >= len(b) {
			return safe, final
		}
		if b[i] != '<' {
			return safe, true
		}
		rest := b[i:]
		switch {
		case bytes.HasPrefix(rest, []byte("<!--")):
			end := bytes.Index(rest[4:], []byte("-->"))
			if end < 0 {
				return safe, final
			}
			i += 4 + end + 3
		case len(rest) < 2:
			return safe, final
		case rest[1] == '!' || rest[1] == '?':
			// <!doctype ...> (or another declaration) / <?xml ...?>
			end := tagEnd(rest)
			if end < 0 {
				return safe, final
			}
			i += end
			if hasFoldPrefix(rest, "<!doctype") {
				safe = i
			}
		default:
			name, complete := tagName(rest[1:])
			if !complete {
				return safe, final
			}
			if name != "html" && name != "head" {
				return safe, true
			}
			end := tagEnd(rest)
			if end < 0 {
				return safe, final
			}
			i += end
			safe = i
			if name == "head" {
				return safe, true
			}
		}
	}
}

// tagName reads an ASCII tag name and reports whether it was terminated
// (by whitespace, '>' or '/') inside b.
func tagName(b []byte) (string, bool) {
	n := 0
	for n < len(b) && (b[n] >= 'a' && b[n] <= 'z' || b[n] >= 'A' && b[n] <= 'Z' || n > 0 && b[n] >= '0' && b[n] <= '9') {
		n++
	}
	if n == len(b) {
		return "", false
	}
	return strings.ToLower(string(b[:n])), true
}

// tagEnd returns the offset just past the '>' closing the tag that starts b,
// skipping quoted attribute values, or -1 when it is not in b yet.
func tagEnd(b []byte) int {
	var quote byte
	for i := 1; i < len(b); i++ {
		c := b[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '>':
			return i + 1
		}
	}
	return -1
}

func hasFoldPrefix(b []byte, prefix string) bool {
	return len(b) >= len(prefix) && strings.EqualFold(string(b[:len(prefix)]), prefix)
}

func isHTMLSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f'
}
