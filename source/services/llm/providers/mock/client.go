// Package mock provides an in-memory [llm.Client] for tests and for
// bootstrap wiring when no real LLM provider is configured.
//
// It never performs network I/O. Tests either drive it by appending
// canned responses to [Client.Responses] (FIFO) or by setting [Client.Handler]
// for full control over per-call behavior.
package mock

import (
	"context"
	"fmt"
	"sync"

	"naokiagents/platform/llm"
)

// Call is a recorded invocation of [Client.Complete].
type Call struct {
	Messages []llm.Message
	Options  llm.CompleteOptions
}

// HandlerFunc is the user-supplied per-call implementation. When set on a
// [Client], it fully replaces the queued-response behavior.
type HandlerFunc func(ctx context.Context, messages []llm.Message, opts llm.CompleteOptions) (llm.CompleteResult, error)

// Client is an in-memory [llm.Client]. The zero value is ready to use;
// with no queued responses and no handler, [Client.Complete] returns a
// fixed canned string so bootstrap wiring with the mock does not crash
// during development.
type Client struct {
	mu        sync.Mutex
	Responses []llm.CompleteResult
	Errors    []error
	Handler   HandlerFunc
	Calls     []Call
}

var _ llm.Client = (*Client)(nil)

func (c *Client) SendMessage(ctx context.Context, msgs []llm.Message, tools []llm.ToolSchema, opts llm.SendOptions) (llm.SendResponse, error) {
	content := "mock: SendMessage not configured"
	if opts.OnContentDelta != nil && content != "" {
		const chunk = 4
		for i := 0; i < len(content); i += chunk {
			end := i + chunk
			if end > len(content) {
				end = len(content)
			}
			opts.OnContentDelta(content[i:end])
		}
	}
	return llm.SendResponse{Content: content, FinishReason: llm.FinishStop}, nil
}

func (c *Client) ModelLimits(string) llm.ModelLimits { return llm.ModelLimits{} }

// New returns an empty [Client]. Callers typically populate Responses or
// Handler before use.
func New() *Client { return &Client{} }

// Complete records the call and returns the next queued response/error. If
// Handler is set it takes precedence over the queues. With nothing queued
// and no handler, a harmless default is returned.
func (c *Client) Complete(ctx context.Context, messages []llm.Message, opts llm.CompleteOptions) (llm.CompleteResult, error) {
	c.mu.Lock()
	c.Calls = append(c.Calls, Call{Messages: messages, Options: opts})
	h := c.Handler
	var (
		res llm.CompleteResult
		err error
	)
	switch {
	case h != nil:
		// drop the lock before calling the handler to avoid deadlocks if it
		// in turn calls back into the client.
		c.mu.Unlock()
		return h(ctx, messages, opts)
	case len(c.Errors) > 0:
		err, c.Errors = c.Errors[0], c.Errors[1:]
	case len(c.Responses) > 0:
		res, c.Responses = c.Responses[0], c.Responses[1:]
	default:
		res = llm.CompleteResult{Content: "mock: no response queued"}
	}
	c.mu.Unlock()
	return res, err
}

// QueueResponse appends a canned response to be returned by a later Complete.
func (c *Client) QueueResponse(r llm.CompleteResult) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Responses = append(c.Responses, r)
}

// QueueError appends a canned error to be returned by a later Complete.
func (c *Client) QueueError(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Errors = append(c.Errors, err)
}

// Recorded returns a snapshot of the calls observed so far.
func (c *Client) Recorded() []Call {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]Call, len(c.Calls))
	copy(out, c.Calls)
	return out
}

func (c *Client) String() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return fmt.Sprintf("mockLLM{calls=%d queued=%d errs=%d handler=%v}", len(c.Calls), len(c.Responses), len(c.Errors), c.Handler != nil)
}
