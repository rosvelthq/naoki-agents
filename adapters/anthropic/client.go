package anthropic

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"codara/core/domain"
	"codara/core/ports"
)

// Ensure Client implements the CompletionPort.
var _ ports.CompletionPort = (*Client)(nil)

const (
	anthropicURL = "https://api.anthropic.com/v1/messages"
	apiVersion   = "2023-06-01"
	model        = "claude-sonnet-4-20250514"
	maxTokens    = 4096
)

// Client is the Anthropic adapter implementing ports.CompletionPort.
type Client struct {
	apiKey string
}

// New returns an Anthropic completion adapter.
func New() *Client {
	return &Client{apiKey: os.Getenv("ANTHROPIC_API_KEY")}
}

// Complete sends the context to Claude and returns the assistant text (implements ports.CompletionPort).
func (c *Client) Complete(ctx *domain.ContextManager) (string, error) {
	if c.apiKey == "" {
		return "", fmt.Errorf("ANTHROPIC_API_KEY not set")
	}
	body, err := ctx.BuildRequestBody(model, maxTokens)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequest(http.MethodPost, anthropicURL, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("x-api-key", c.apiKey)
	req.Header.Set("anthropic-version", apiVersion)
	req.Header.Set("content-type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("anthropic api %s: %s", resp.Status, string(b))
	}

	var out struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	var text strings.Builder
	for _, block := range out.Content {
		if block.Type == "text" {
			text.WriteString(block.Text)
		}
	}
	return text.String(), nil
}

// Call sends the current context to Claude and returns the assistant text (convenience; uses default client).
func Call(ctx *domain.ContextManager) (string, error) {
	return New().Complete(ctx)
}
