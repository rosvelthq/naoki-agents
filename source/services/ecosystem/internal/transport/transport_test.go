package transport

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type doerFunc func(*http.Request) (*http.Response, error)

func (f doerFunc) Do(r *http.Request) (*http.Response, error) { return f(r) }

func respondWith(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     make(http.Header),
	}
}

// TestDo_AFailingStatusIsAResponseNotAnError is this package's whole contract.
// Deciding what a status means belongs to the protocol, so a 500 has to reach
// the caller intact rather than being turned into an error here — an earlier
// version decided for the caller and had to keep its own copy of the protocol's
// error codes to do it.
func TestDo_AFailingStatusIsAResponseNotAnError(t *testing.T) {
	for _, status := range []int{400, 404, 409, 500, 503} {
		c := New(doerFunc(func(*http.Request) (*http.Response, error) {
			return respondWith(status, `{"code":"NOT_FOUND","error":"gone"}`), nil
		}))

		got, err := c.Do(context.Background(), http.MethodGet, "http://node.invalid/x", nil, 0)
		if err != nil {
			t.Fatalf("status %d became an error: %v", status, err)
		}
		if got.Status != status {
			t.Errorf("status = %d, want %d", got.Status, status)
		}
		if string(got.Body) == "" {
			t.Errorf("status %d: the body a caller has to decode was dropped", status)
		}
	}
}

func TestDo_TransportFailureIsKindTransport(t *testing.T) {
	sentinel := errors.New("dial tcp: no route to host")
	c := New(doerFunc(func(*http.Request) (*http.Response, error) { return nil, sentinel }))

	_, err := c.Do(context.Background(), http.MethodGet, "http://node.invalid/x", nil, 0)
	var f *Failure
	if !errors.As(err, &f) {
		t.Fatalf("err = %v, want *Failure", err)
	}
	if f.Kind != KindTransport {
		t.Errorf("kind = %d, want KindTransport", f.Kind)
	}
	// The cause must survive: a driver wraps this in a contract error and a
	// retry loop upstream still has to recognise a cancelled context.
	if !errors.Is(err, sentinel) {
		t.Error("the cause did not survive the Failure")
	}
}

func TestDo_ACancelledContextStaysRecognizable(t *testing.T) {
	c := New(doerFunc(func(r *http.Request) (*http.Response, error) {
		return nil, r.Context().Err()
	}))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := c.Do(ctx, http.MethodGet, "http://node.invalid/x", nil, 0)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("errors.Is(err, context.Canceled) = false, err = %v", err)
	}
}

func TestDo_AnUnbuildableRequestIsKindRequest(t *testing.T) {
	c := New(doerFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("the doer must not be reached")
		return nil, nil
	}))

	// A control character in the method makes http.NewRequest refuse.
	_, err := c.Do(context.Background(), "BAD\nMETHOD", "http://node.invalid/x", nil, 0)
	var f *Failure
	if !errors.As(err, &f) {
		t.Fatalf("err = %v, want *Failure", err)
	}
	if f.Kind != KindRequest {
		t.Errorf("kind = %d, want KindRequest", f.Kind)
	}
}

type errReader struct{ err error }

func (e errReader) Read([]byte) (int, error) { return 0, e.err }

func TestDo_ATruncatedBodyIsKindRead(t *testing.T) {
	boom := errors.New("connection reset")
	c := New(doerFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(errReader{err: boom}),
			Header:     make(http.Header),
		}, nil
	}))

	_, err := c.Do(context.Background(), http.MethodGet, "http://node.invalid/x", nil, 0)
	var f *Failure
	if !errors.As(err, &f) {
		t.Fatalf("err = %v, want *Failure", err)
	}
	if f.Kind != KindRead {
		t.Errorf("kind = %d, want KindRead", f.Kind)
	}
	if !errors.Is(err, boom) {
		t.Error("the read cause did not survive")
	}
}

// TestDo_HeadersDependOnWhetherThereIsABody: a GET with no body must not claim
// to be sending JSON.
func TestDo_HeadersDependOnWhetherThereIsABody(t *testing.T) {
	var withBody, withoutBody http.Header

	c := New(doerFunc(func(r *http.Request) (*http.Response, error) {
		if r.Body == nil || r.ContentLength == 0 {
			withoutBody = r.Header.Clone()
		} else {
			withBody = r.Header.Clone()
		}
		return respondWith(http.StatusOK, "{}"), nil
	}))

	if _, err := c.Do(context.Background(), http.MethodGet, "http://node.invalid/x", nil, 0); err != nil {
		t.Fatalf("GET: %v", err)
	}
	if _, err := c.Do(context.Background(), http.MethodPost, "http://node.invalid/x", []byte(`{"a":1}`), 0); err != nil {
		t.Fatalf("POST: %v", err)
	}

	if got := withoutBody.Get("Content-Type"); got != "" {
		t.Errorf("a bodyless request claims Content-Type %q", got)
	}
	if got := withBody.Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	for name, h := range map[string]http.Header{"with body": withBody, "without body": withoutBody} {
		if got := h.Get("Accept"); got != "application/json" {
			t.Errorf("%s: Accept = %q", name, got)
		}
	}
}

// TestDo_BodyIsCapped keeps a node from making a caller allocate without bound.
func TestDo_BodyIsCapped(t *testing.T) {
	huge := strings.Repeat("x", maxBody+4096)
	c := New(doerFunc(func(*http.Request) (*http.Response, error) {
		return respondWith(http.StatusOK, huge), nil
	}))

	got, err := c.Do(context.Background(), http.MethodGet, "http://node.invalid/x", nil, 0)
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	if len(got.Body) != maxBody {
		t.Errorf("read %d bytes, want the cap of %d", len(got.Body), maxBody)
	}
}

// TestDo_TimeoutBoundsTheCall, and a zero timeout leaves the deadline to ctx.
func TestDo_TimeoutBoundsTheCall(t *testing.T) {
	var sawDeadline, sawNoDeadline bool

	c := New(doerFunc(func(r *http.Request) (*http.Response, error) {
		if _, ok := r.Context().Deadline(); ok {
			sawDeadline = true
		} else {
			sawNoDeadline = true
		}
		return respondWith(http.StatusOK, "{}"), nil
	}))

	if _, err := c.Do(context.Background(), http.MethodGet, "http://node.invalid/x", nil, time.Minute); err != nil {
		t.Fatalf("with timeout: %v", err)
	}
	if _, err := c.Do(context.Background(), http.MethodGet, "http://node.invalid/x", nil, 0); err != nil {
		t.Fatalf("without timeout: %v", err)
	}
	if !sawDeadline {
		t.Error("a timeout did not reach the request context")
	}
	if !sawNoDeadline {
		t.Error("a zero timeout invented a deadline")
	}
}

func TestNew_NilDoerStillWorks(t *testing.T) {
	if c := New(nil); c == nil || c.doer == nil {
		t.Fatal("New(nil) must supply a default client")
	}
}

// http.Client.Timeout caps the entire round trip and wins over the context, so a
// default here silently shortens every call the caller asked to run longer. It
// did: Provision passes a ten-minute bound and died at thirty seconds against a
// cold image pull. Conformance never saw it because the small test image came
// back in time.
//
// Deadlines belong to the caller, through ctx. Connect and TLS bounds live on
// the Transport, where they only make a dead node fail fast.
func TestDefaultClientLeavesTheDeadlineToTheCaller(t *testing.T) {
	c := New(nil)
	hc, ok := c.doer.(*http.Client)
	if !ok {
		t.Fatalf("default doer is %T, want *http.Client", c.doer)
	}
	if hc.Timeout != 0 {
		t.Fatalf("default client Timeout = %s, want 0: it caps the whole round trip "+
			"and overrides any longer deadline the caller passed", hc.Timeout)
	}
	tr, ok := hc.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("default transport is %T, want *http.Transport", hc.Transport)
	}
	if tr.TLSHandshakeTimeout == 0 {
		t.Fatal("no TLS handshake bound: a dead node should fail fast, not hang")
	}
	if tr.ResponseHeaderTimeout != 0 {
		t.Fatalf("ResponseHeaderTimeout = %s, want 0: the node holds a provision "+
			"open while it boots, so bounding headers would cap a boot", tr.ResponseHeaderTimeout)
	}
}
