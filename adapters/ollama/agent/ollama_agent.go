package agent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"

	"codara/core/lib/chat"
	"codara/core/lib/tools"
	"codara/core/ports"
)

var _ ports.Agent = (*Client)(nil)

const (
	defaultBaseURL = "http://localhost:11434"
	defaultModel   = "phi3:mini"
	baseURLEnv     = "OLLAMA_BASE_URL"
	modelEnv       = "OLLAMA_MODEL"
	nativeToolsEnv = "OLLAMA_NATIVE_TOOLS"
	numPredictEnv  = "OLLAMA_NUM_PREDICT"
)

// Client is the Ollama adapter with native tool-use support via /api/chat.
type Client struct {
	baseURL        string
	model          string
	toolSpecs      []tools.Spec
	useNativeTools bool
}

// New returns an Ollama adapter using the local Ollama server.
// OLLAMA_BASE_URL overrides the server URL (default: http://localhost:11434).
// OLLAMA_MODEL overrides the model (default: phi3:mini).
func New(specs []tools.Spec) *Client {
	baseURL := os.Getenv(baseURLEnv)
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	model := os.Getenv(modelEnv)
	if model == "" {
		model = defaultModel
	}
	return &Client{
		baseURL:        baseURL,
		model:          model,
		toolSpecs:      specs,
		useNativeTools: NativeToolsEnabled(),
	}
}

// NativeToolsEnabled reports whether Ollama native tool-calling is enabled.
// Default is disabled so models like phi3:mini work out-of-the-box.
func NativeToolsEnabled() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(nativeToolsEnv)))
	switch v {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

// Complete sends the context to Ollama with tool definitions and returns a structured Response.
func (c *Client) Complete(ctx *chat.ContextManager) (*chat.Response, error) {
	body, err := c.buildRequestBody(ctx)
	if err != nil {
		return nil, err
	}
	url := c.baseURL + "/api/chat"
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ollama: request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		if c.useNativeTools && strings.Contains(string(b), "does not support tools") {
			return nil, fmt.Errorf(
				"ollama model %q does not support native tools; set %s=0 (fallback mode) or choose a tool-capable model",
				c.model,
				nativeToolsEnv,
			)
		}
		return nil, fmt.Errorf("ollama api %s: %s", resp.Status, string(b))
	}

	var apiResp ollamaResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, fmt.Errorf("ollama: decode response: %w", err)
	}
	return apiResp.toResponse(), nil
}

// --- request serialization ---

type ollamaRequest struct {
	Model    string                 `json:"model"`
	Messages []ollamaMessage        `json:"messages"`
	Tools    []ollamaTool           `json:"tools,omitempty"`
	Format   string                 `json:"format,omitempty"`
	Options  map[string]interface{} `json:"options,omitempty"`
	Stream   bool                   `json:"stream"`
}

type ollamaMessage struct {
	Role      string           `json:"role"`
	Content   string           `json:"content,omitempty"`
	ToolCalls []ollamaToolCall `json:"tool_calls,omitempty"`
}

type ollamaToolCall struct {
	Function ollamaToolCallFunc `json:"function"`
}

type ollamaToolCallFunc struct {
	Name      string                 `json:"name"`
	Arguments map[string]interface{} `json:"arguments"`
}

type ollamaTool struct {
	Type     string         `json:"type"`
	Function ollamaToolFunc `json:"function"`
}

type ollamaToolFunc struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Parameters  map[string]interface{} `json:"parameters"`
}

func (c *Client) buildRequestBody(ctx *chat.ContextManager) ([]byte, error) {
	msgs := serializeMessages(ctx.System(), ctx.Messages())
	body := ollamaRequest{
		Model:    c.model,
		Messages: msgs,
		Stream:   false,
		Options:  map[string]interface{}{"num_predict": ollamaNumPredict()},
	}
	if c.useNativeTools && len(c.toolSpecs) > 0 {
		body.Tools = specsToOllamaTools(c.toolSpecs)
	} else {
		// In fallback mode force JSON-mode responses to reduce markdown wrappers.
		body.Format = "json"
	}
	return json.Marshal(body)
}

func ollamaNumPredict() int {
	v := strings.TrimSpace(os.Getenv(numPredictEnv))
	if v == "" {
		return 2048
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return 2048
	}
	return n
}

// serializeMessages flattens chat.Messages into the Ollama/OpenAI flat message list.
// tool_result parts become separate {"role":"tool"} messages.
func serializeMessages(system string, msgs []chat.Message) []ollamaMessage {
	out := make([]ollamaMessage, 0, len(msgs)+1)
	if system != "" {
		out = append(out, ollamaMessage{Role: "system", Content: system})
	}
	for _, m := range msgs {
		switch m.Role {
		case "assistant":
			out = append(out, assistantMessage(m.Parts))
		default:
			out = append(out, userMessages(m.Parts)...)
		}
	}
	return out
}

// assistantMessage converts an assistant chat.Message into a single Ollama message.
// Tool calls are placed in ToolCalls; any text content is included.
func assistantMessage(parts []chat.Part) ollamaMessage {
	msg := ollamaMessage{Role: "assistant"}
	for _, p := range parts {
		switch p.Type {
		case "text":
			msg.Content += p.Text
		case "tool_use":
			msg.ToolCalls = append(msg.ToolCalls, ollamaToolCall{
				Function: ollamaToolCallFunc{
					Name:      p.ToolName,
					Arguments: p.ToolInput,
				},
			})
		}
	}
	return msg
}

// userMessages expands a user chat.Message into one or more Ollama messages.
// Each tool_result becomes its own {"role":"tool"} message; plain text becomes a {"role":"user"}.
func userMessages(parts []chat.Part) []ollamaMessage {
	var out []ollamaMessage
	var textBuf string
	for _, p := range parts {
		switch p.Type {
		case "text":
			textBuf += p.Text
		case "tool_result":
			if textBuf != "" {
				out = append(out, ollamaMessage{Role: "user", Content: textBuf})
				textBuf = ""
			}
			content := p.ToolResultOutput
			if p.ToolResultError {
				content = "error: " + content
			}
			out = append(out, ollamaMessage{Role: "tool", Content: content})
		}
	}
	if textBuf != "" {
		out = append(out, ollamaMessage{Role: "user", Content: textBuf})
	}
	return out
}

func specsToOllamaTools(specs []tools.Spec) []ollamaTool {
	out := make([]ollamaTool, 0, len(specs))
	for _, s := range specs {
		properties := make(map[string]interface{})
		var required []string
		for _, p := range s.Parameters {
			properties[p.Name] = map[string]interface{}{
				"type":        jsonSchemaType(p.Type),
				"description": p.Description,
			}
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
		out = append(out, ollamaTool{
			Type: "function",
			Function: ollamaToolFunc{
				Name:        s.Name,
				Description: s.Description,
				Parameters:  schema,
			},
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

type ollamaResponse struct {
	Message    ollamaResponseMessage `json:"message"`
	DoneReason string                `json:"done_reason"`
	Done       bool                  `json:"done"`
}

type ollamaResponseMessage struct {
	Role      string           `json:"role"`
	Content   string           `json:"content"`
	ToolCalls []ollamaToolCall `json:"tool_calls"`
}

func (r *ollamaResponse) toResponse() *chat.Response {
	var parts []chat.Part

	if r.Message.Content != "" {
		parts = append(parts, chat.TextPart(r.Message.Content))
	}

	for i, tc := range r.Message.ToolCalls {
		id := fmt.Sprintf("call_%d", i+1)
		parts = append(parts, chat.ToolUsePart(id, tc.Function.Name, tc.Function.Arguments))
	}

	stopReason := "end_turn"
	if len(r.Message.ToolCalls) > 0 {
		stopReason = "tool_use"
	}

	return &chat.Response{Parts: parts, StopReason: stopReason}
}

// Call sends the current context to Ollama and returns the structured response.
func Call(ctx *chat.ContextManager) (*chat.Response, error) {
	return New(nil).Complete(ctx)
}
