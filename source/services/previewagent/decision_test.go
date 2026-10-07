package previewagent

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequestQualifies(t *testing.T) {
	base := func() *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Sec-Fetch-Dest", "iframe")
		r.Header.Set("Sec-Fetch-Mode", "navigate")
		return r
	}
	cases := []struct {
		name    string
		mutate  func(*http.Request)
		optedIn bool
		want    bool
	}{
		{name: "iframe navigation", optedIn: true, want: true},
		{name: "document navigation", optedIn: true, want: true, mutate: func(r *http.Request) { r.Header.Set("Sec-Fetch-Dest", "Document ") }},
		{name: "no opt-in", optedIn: false},
		{name: "no sec-fetch headers", optedIn: true, mutate: func(r *http.Request) { r.Header.Del("Sec-Fetch-Dest"); r.Header.Del("Sec-Fetch-Mode") }},
		{name: "script destination", optedIn: true, mutate: func(r *http.Request) { r.Header.Set("Sec-Fetch-Dest", "script") }},
		{name: "embed destination", optedIn: true, mutate: func(r *http.Request) { r.Header.Set("Sec-Fetch-Dest", "embed") }},
		{name: "cors mode", optedIn: true, mutate: func(r *http.Request) { r.Header.Set("Sec-Fetch-Mode", "cors") }},
		{name: "head method", optedIn: true, mutate: func(r *http.Request) { r.Method = http.MethodHead }},
		{name: "post method", optedIn: true, mutate: func(r *http.Request) { r.Method = http.MethodPost }},
		{name: "websocket upgrade", optedIn: true, mutate: func(r *http.Request) {
			r.Header.Set("Connection", "keep-alive, Upgrade")
			r.Header.Set("Upgrade", "websocket")
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := base()
			if tc.mutate != nil {
				tc.mutate(r)
			}
			if got := RequestQualifies(r, tc.optedIn); got != tc.want {
				t.Fatalf("RequestQualifies = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestPrepareUpstreamRequest(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, h := range []string{"Accept-Encoding", "If-None-Match", "If-Modified-Since", "If-Range", "Range"} {
		r.Header.Set(h, "x")
	}
	r.Header.Set("Accept", "text/html")
	PrepareUpstreamRequest(r)
	for _, h := range []string{"Accept-Encoding", "If-None-Match", "If-Modified-Since", "If-Range", "Range"} {
		if r.Header.Get(h) != "" {
			t.Errorf("%s survived", h)
		}
	}
	if r.Header.Get("Accept") != "text/html" {
		t.Error("unrelated header dropped")
	}
}

const testPage = "<!DOCTYPE html><html lang=\"en\"><head><title>t</title></head><body>hi</body></html>"

func htmlResponse(method string, status int, contentType, encoding string) *http.Response {
	res := &http.Response{
		StatusCode:    status,
		Header:        http.Header{},
		Body:          io.NopCloser(strings.NewReader(testPage)),
		ContentLength: int64(len(testPage)),
		Request:       httptest.NewRequest(method, "/", nil),
	}
	res.Header.Set("Content-Type", contentType)
	res.Header.Set("Content-Length", "77")
	res.Header.Set("ETag", `"abc"`)
	if encoding != "" {
		res.Header.Set("Content-Encoding", encoding)
	}
	return res
}

func TestInjectResponse(t *testing.T) {
	a := mustNew(t, nil)
	cases := []struct {
		name   string
		agent  *Agent
		res    *http.Response
		inject bool
	}{
		{name: "html 200", agent: a, res: htmlResponse(http.MethodGet, 200, "text/html; charset=utf-8", ""), inject: true},
		{name: "identity encoding", agent: a, res: htmlResponse(http.MethodGet, 200, "text/html", "identity"), inject: true},
		{name: "nil agent", agent: nil, res: htmlResponse(http.MethodGet, 200, "text/html", "")},
		{name: "non-200", agent: a, res: htmlResponse(http.MethodGet, 404, "text/html", "")},
		{name: "head request", agent: a, res: htmlResponse(http.MethodHead, 200, "text/html", "")},
		{name: "json", agent: a, res: htmlResponse(http.MethodGet, 200, "application/json", "")},
		{name: "text", agent: a, res: htmlResponse(http.MethodGet, 200, "text/plain", "")},
		{name: "bad content type", agent: a, res: htmlResponse(http.MethodGet, 200, "text/html; ===", "")},
		{name: "gzip", agent: a, res: htmlResponse(http.MethodGet, 200, "text/html", "gzip")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.agent.InjectResponse(tc.res)
			body, err := io.ReadAll(tc.res.Body)
			if err != nil {
				t.Fatal(err)
			}
			if !tc.inject {
				if string(body) != testPage || tc.res.Header.Get("ETag") == "" || tc.res.Header.Get("Content-Length") == "" || tc.res.ContentLength != int64(len(testPage)) {
					t.Fatalf("response must pass through untouched: %q %v", body, tc.res.Header)
				}
				return
			}
			want := `<!DOCTYPE html><html lang="en"><head>` + a.Tag() + `<title>t</title>`
			if !strings.HasPrefix(string(body), want) || strings.Count(string(body), "data-naoki-agent") != 1 {
				t.Fatalf("body = %q, want prefix %q", body, want)
			}
			if tc.res.Header.Get("Content-Length") != "" || tc.res.Header.Get("ETag") != "" || tc.res.ContentLength != -1 {
				t.Fatalf("Content-Length/ETag must be dropped: %v len=%d", tc.res.Header, tc.res.ContentLength)
			}
		})
	}
}
