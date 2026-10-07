package previewagent

import (
	"io"
	"strings"
	"testing"
)

// chunkReader returns its chunks one Read at a time, like a streaming body.
type chunkReader struct{ chunks []string }

func (c *chunkReader) Read(p []byte) (int, error) {
	if len(c.chunks) == 0 {
		return 0, io.EOF
	}
	n := copy(p, c.chunks[0])
	c.chunks[0] = c.chunks[0][n:]
	if c.chunks[0] == "" {
		c.chunks = c.chunks[1:]
	}
	return n, nil
}

func (c *chunkReader) Close() error { return nil }

func TestInjector_insertionPoints(t *testing.T) {
	const tag = "<T>"
	big := strings.Repeat("<!-- pad -->", 1000) // > sniff limit without a head
	cases := []struct {
		name   string
		chunks []string
		want   string
	}{
		{"after head", []string{"<!doctype html><html><head><title>x</title>"}, "<!doctype html><html><head><T><title>x</title>"},
		{"head with attributes", []string{"<html><HEAD data-x=\"a>b\">x"}, "<html><HEAD data-x=\"a>b\"><T>x"},
		{"head split across chunks", []string{"<!DOCTYPE html>", "<html><he", "ad>", "<title>"}, "<!DOCTYPE html><html><head><T><title>"},
		{"no head, body follows", []string{"<!DOCTYPE html><html><body>x"}, "<!DOCTYPE html><html><T><body>x"},
		{"doctype then body", []string{"<!doctype html>\n<body>x"}, "<!doctype html><T>\n<body>x"},
		{"fragment", []string{"<div>x</div>"}, "<T><div>x</div>"},
		{"plain text", []string{"hello"}, "<T>hello"},
		{"comment before doctype", []string{"<!-- c --><!DOCTYPE html><head>"}, "<!-- c --><!DOCTYPE html><head><T>"},
		{"bom", []string{"\xef\xbb\xbf<!DOCTYPE html><p>"}, "\xef\xbb\xbf<!DOCTYPE html><T><p>"},
		{"empty", nil, "<T>"},
		{"headline is not head", []string{"<!doctype html><header>x"}, "<!doctype html><T><header>x"},
		{"sniff limit", []string{"<!DOCTYPE html>" + big, "<head>"}, "<!DOCTYPE html><T>" + big + "<head>"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := &chunkReader{chunks: append([]string(nil), tc.chunks...)}
			got, err := io.ReadAll(newInjector(src, []byte(tag)))
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tc.want {
				t.Fatalf("got  %q\nwant %q", trimForLog(string(got)), trimForLog(tc.want))
			}
		})
	}
}

func trimForLog(s string) string {
	if len(s) > 120 {
		return s[:60] + "…" + s[len(s)-60:]
	}
	return s
}

// The injector holds back no more than the prologue: once <head> is seen the
// rest is read straight from the source.
func TestInjector_doesNotBufferWholeBody(t *testing.T) {
	rest := strings.Repeat("x", 1<<20)
	src := &chunkReader{chunks: []string{"<html><head>", rest}}
	inj := newInjector(src, []byte("<T>"))
	first := make([]byte, 64)
	n, err := inj.Read(first)
	if err != nil {
		t.Fatal(err)
	}
	if string(first[:n]) != "<html><head><T>" {
		t.Fatalf("first read = %q", first[:n])
	}
	if len(src.chunks) != 1 || len(src.chunks[0]) != len(rest) {
		t.Fatal("injector consumed past the prologue before it was asked to")
	}
}
