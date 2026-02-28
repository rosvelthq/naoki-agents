package mock

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"

	"codara/core/domain"
	"codara/core/ports"
)

var _ ports.CompletionPort = (*Client)(nil)

const scenarioEnv = "MOCK_SCENARIO"

// Client replays a scripted sequence of responses, acting as a deterministic LLM.
// It loads responses from a JSON file (array of strings) and supports simple
// variable substitution (e.g. {{pid}}) extracted from tool results.
type Client struct {
	responses []string
	step      int
	vars      map[string]string
}

// New returns a mock client that loads the scenario from the MOCK_SCENARIO env var.
func New() *Client {
	path := os.Getenv(scenarioEnv)
	if path == "" {
		fmt.Fprintf(os.Stderr, "mock: %s not set — point it to a scenario JSON file\n", scenarioEnv)
		os.Exit(1)
	}
	return NewFromFile(path)
}

// NewFromFile returns a mock client that replays the scenario at the given path.
// The file must be a JSON array of strings, each string being a raw LLM response.
func NewFromFile(path string) *Client {
	data, err := os.ReadFile(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "mock: cannot read scenario %s: %v\n", path, err)
		os.Exit(1)
	}
	var responses []string
	if err := json.Unmarshal(data, &responses); err != nil {
		fmt.Fprintf(os.Stderr, "mock: invalid scenario JSON in %s: %v\n", path, err)
		os.Exit(1)
	}
	return &Client{
		responses: responses,
		vars:      make(map[string]string),
	}
}

// Complete returns the next scripted response, with variable substitution applied.
func (c *Client) Complete(ctx *domain.ContextManager) (string, error) {
	if c.step >= len(c.responses) {
		return `{"tool": "done", "params": {"summary": "mock scenario completed — no more scripted steps"}}`, nil
	}

	msgs := ctx.Messages()
	if len(msgs) > 0 {
		c.extractVars(msgs[len(msgs)-1].Content)
	}

	resp := c.responses[c.step]
	c.step++

	for k, v := range c.vars {
		resp = strings.ReplaceAll(resp, "{{"+k+"}}", v)
	}

	return resp, nil
}

var pidRe = regexp.MustCompile(`pid[=:]\s*(\d+)`)

// extractVars pulls dynamic values (like PIDs) from tool results so they can
// be substituted into subsequent scripted responses via {{pid}} placeholders.
func (c *Client) extractVars(content string) {
	if m := pidRe.FindStringSubmatch(content); len(m) > 1 {
		c.vars["pid"] = m[1]
	}
}

// Call is a convenience wrapper that creates a new client and completes once.
func Call(ctx *domain.ContextManager) (string, error) {
	return New().Complete(ctx)
}
