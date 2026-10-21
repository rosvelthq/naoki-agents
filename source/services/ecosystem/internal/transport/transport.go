// Package transport is the HTTP plumbing behind the drivers that speak to a
// node over the network. It knows how to send bytes and get bytes back, and
// nothing at all about the ecosystem protocol.
//
// That boundary is the point. An earlier split gave this package the job of
// decoding the protocol's error body, which forced it to keep its own copy of
// the error-code table as string literals — the code cannot import the contract
// that defines them without an import cycle. Two copies of a protocol is the
// exact defect this whole service was created to remove, so the decoding moved
// out and stayed out: see ecosystem.ErrorFromResponse.
package transport

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"time"
)

// maxBody bounds what a node can make a caller allocate.
const maxBody = 2 << 20

// Doer is the one thing this package needs from an HTTP client.
type Doer interface {
	Do(req *http.Request) (*http.Response, error)
}

// Client sends requests. Build it with New.
type Client struct {
	doer Doer
}

// New returns a client over doer. It returns the concrete type: callers in this
// module are the only ones who can see it, and handing them an interface would
// hide methods without hiding anything else.
// The default client deliberately sets no http.Client.Timeout. That field caps
// the whole round trip and wins over the context, so a 30s default silently
// capped every call the caller had asked to run longer — Provision above all,
// which blocks while the node pulls an image and boots a machine. A small test
// image came back inside 30s and hid it; a real one did not.
//
// Deadlines belong to the caller and arrive through ctx (see Do). What stays
// here is only what makes a dead node fail fast instead of hanging: connect and
// TLS. No ResponseHeaderTimeout — the node holds a provision open on purpose.
func New(doer Doer) *Client {
	if doer == nil {
		doer = &http.Client{
			Transport: &http.Transport{
				Proxy:                 http.ProxyFromEnvironment,
				DialContext:           (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
				TLSHandshakeTimeout:   10 * time.Second,
				ExpectContinueTimeout: time.Second,
				MaxIdleConns:          100,
				IdleConnTimeout:       90 * time.Second,
			},
		}
	}
	return &Client{doer: doer}
}

// Response is what came back. Whether a status is a failure, and what the body
// means, are questions about a protocol — so they belong to the caller.
type Response struct {
	Status int
	Body   []byte
}

// Kind says which part of a local round trip failed, so the caller can map it
// to a contract code without parsing a message.
type Kind uint8

const (
	// KindRequest is a request that could not even be built: a bad method, an
	// unparseable URL. Retrying it unchanged cannot help.
	KindRequest Kind = iota + 1

	// KindTransport is a request that left, or may have left, and produced no
	// answer. Nothing is known about whether it took effect.
	KindTransport

	// KindRead is an answer that started arriving and did not finish.
	KindRead
)

// Failure is a local round-trip failure. It keeps the cause so errors.Is still
// recognises a cancelled or expired context through it.
type Failure struct {
	Kind  Kind
	Cause error
}

func (f *Failure) Error() string { return f.Cause.Error() }

// Unwrap exposes the cause, which is how a cancelled context stays visible to
// errors.Is after a driver has wrapped this in a contract error.
func (f *Failure) Unwrap() error { return f.Cause }

// Do sends body to url and returns what came back. A nil body sends no body and
// no Content-Type. A timeout of zero leaves the deadline to ctx alone.
//
// It returns an error only when there is no answer to report. Any status the
// node produced — including 500 — comes back as a Response, because deciding
// what a status means is the protocol's job.
func (c *Client) Do(
	ctx context.Context,
	method, url string,
	body []byte,
	timeout time.Duration,
	headers ...http.Header,
) (Response, error) {
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return Response{}, &Failure{Kind: KindRequest, Cause: err}
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	for _, h := range headers {
		for key, values := range h {
			req.Header[key] = append([]string(nil), values...)
		}
	}

	resp, err := c.doer.Do(req)
	if err != nil {
		return Response{}, &Failure{Kind: KindTransport, Cause: err}
	}
	defer func() { _ = resp.Body.Close() }()

	payload, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return Response{}, &Failure{Kind: KindRead, Cause: err}
	}
	return Response{Status: resp.StatusCode, Body: payload}, nil
}
