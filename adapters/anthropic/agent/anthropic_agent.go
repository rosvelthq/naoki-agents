package agent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"

	"codara/core/lib/chat"
	"codara/core/lib/httpretry"
	"codara/core/lib/tools"
	"codara/core/ports"
)

var _ ports.Agent = (*Client)(nil)

const (
	anthropicURL    = "https://api.anthropic.com/v1/messages"
	apiVersion      = "2023-06-01"
	defaultModel    = "claude-sonnet-4-20250514"
	claudeCodeModel = "claude-sonnet-4-6"
	maxTokens       = 4096
	modelEnvVar     = "ANTHROPIC_MODEL"
)

// Client is the Anthropic adapter with native tool-use support.
type Client struct {
	apiKey    string
	model     string
	toolSpecs []tools.Spec
}

// New returns an Anthropic adapter with native tool-use.
func New(specs []tools.Spec) *Client {
	model := os.Getenv(modelEnvVar)
	if model == "" {
		model = defaultModel
	}
	return &Client{apiKey: os.Getenv("ANTHROPIC_API_KEY"), model: model, toolSpecs: specs}
}

// NewCode returns an Anthropic adapter configured for Claude Code with native tool-use.
func NewCode(specs []tools.Spec) *Client {
	model := os.Getenv(modelEnvVar)
	if model == "" {
		model = claudeCodeModel
	}
	return &Client{apiKey: os.Getenv("ANTHROPIC_API_KEY"), model: model, toolSpecs: specs}
}

// Complete sends the context to Claude with tool definitions and returns a structured Response.
// Retries automatically on 429 / 5xx via httpretry.
func (c *Client) Complete(ctx *chat.ContextManager) (*chat.Response, error) {
	if c.apiKey == "" {
		return nil, fmt.Errorf("ANTHROPIC_API_KEY not set")
	}
	body, err := c.buildRequestBody(ctx)
	if err != nil {
		return nil, err
	}
	apiKey := c.apiKey
	resp, err := httpretry.Do(func() (*http.Request, error) {
		req, err := http.NewRequest(http.MethodPost, anthropicURL, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("x-api-key", apiKey)
		req.Header.Set("anthropic-version", apiVersion)
		req.Header.Set("content-type", "application/json")
		return req, nil
	})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("anthropic api %s: %s", resp.Status, string(b))
	}

	var apiResp anthropicResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, err
	}
	return apiResp.toResponse(), nil
}

// --- request serialization ---

func (c *Client) buildRequestBody(ctx *chat.ContextManager) ([]byte, error) {
	body := map[string]interface{}{
		"model":      c.model,
		"max_tokens": maxTokens,
		"system":     ctx.System(),
		"messages":   serializeMessages(ctx.Messages()),
	}
	if len(c.toolSpecs) > 0 {
		body["tools"] = specsToAnthropicTools(c.toolSpecs)
	}
	return json.Marshal(body)
}

func serializeMessages(msgs []chat.Message) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(msgs))
	for _, m := range msgs {
		msg := map[string]interface{}{"role": m.Role}

		if len(m.Parts) == 1 && m.Parts[0].Type == "text" {
			msg["content"] = m.Parts[0].Text
		} else {
			msg["content"] = serializeParts(m.Parts)
		}
		out = append(out, msg)
	}
	return out
}

func serializeParts(parts []chat.Part) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(parts))
	for _, p := range parts {
		switch p.Type {
		case "text":
			out = append(out, map[string]interface{}{
				"type": "text",
				"text": p.Text,
			})
		case "tool_use":
			out = append(out, map[string]interface{}{
				"type":  "tool_use",
				"id":    p.ToolUseID,
				"name":  p.ToolName,
				"input": p.ToolInput,
			})
		case "tool_result":
			block := map[string]interface{}{
				"type":        "tool_result",
				"tool_use_id": p.ToolResultID,
				"content":     p.ToolResultOutput,
			}
			if p.ToolResultError {
				block["is_error"] = true
			}
			out = append(out, block)
		}
	}
	return out
}

// specsToAnthropicTools converts our Spec slice to the Anthropic tools array format.
func specsToAnthropicTools(specs []tools.Spec) []map[string]interface{} {
	out := make([]map[string]interface{}, 0, len(specs))
	for _, s := range specs {
		properties := make(map[string]interface{})
		var required []string
		for _, p := range s.Parameters {
			prop := map[string]interface{}{
				"type":        jsonSchemaType(p.Type),
				"description": p.Description,
			}
			properties[p.Name] = prop
			if p.Required {
				required = append(required, p.Name)
			}
		}
		schema := map[string]interface{}{
			"type":       "object",
			"properties": properties,
		}
		if len(required) > 0 {
			schema["required"] = required
		}
		out = append(out, map[string]interface{}{
			"name":         s.Name,
			"description":  s.Description,
			"input_schema": schema,
		})
	}
	return out
}

func jsonSchemaType(t string) string {
	switch t {
	case "integer":
		return "integer"
	case "boolean":
		return "boolean"
	default:
		return "string"
	}
}

// --- response deserialization ---

type anthropicResponse struct {
	Content    []anthropicContentBlock `json:"content"`
	StopReason string                 `json:"stop_reason"`
}

type anthropicContentBlock struct {
	Type  string                 `json:"type"`
	Text  string                 `json:"text,omitempty"`
	ID    string                 `json:"id,omitempty"`
	Name  string                 `json:"name,omitempty"`
	Input map[string]interface{} `json:"input,omitempty"`
}

func (r *anthropicResponse) toResponse() *chat.Response {
	parts := make([]chat.Part, 0, len(r.Content))
	for _, block := range r.Content {
		switch block.Type {
		case "text":
			parts = append(parts, chat.TextPart(block.Text))
		case "tool_use":
			parts = append(parts, chat.ToolUsePart(block.ID, block.Name, block.Input))
		}
	}
	return &chat.Response{
		Parts:      parts,
		StopReason: r.StopReason,
	}
}

// Call sends the current context to Claude and returns the structured response.
func Call(ctx *chat.ContextManager) (*chat.Response, error) {
	return New(nil).Complete(ctx)
}
