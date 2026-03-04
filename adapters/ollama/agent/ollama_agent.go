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
	"codara/core/ports"
)

var _ ports.Agent = (*Client)(nil)

const (
	defaultBaseURL    = "http://localhost:11434"
	defaultModel      = "qwen2.5:7b" //phi3:mini
	defaultNumPredict = 4096
	baseURLEnv        = "OLLAMA_BASE_URL"
	modelEnv          = "OLLAMA_MODEL"
	numPredictEnv     = "OLLAMA_NUM_PREDICT"
)

// Client calls the Ollama /api/generate endpoint with a single consolidated
// prompt per turn — the same architecture that makes the claudecode adapter
// reliable. Small local models handle one-shot prompts far better than
// multi-turn chat with tool state.
type Client struct {
	baseURL    string
	model      string
	numPredict int
}

// New returns an Ollama adapter.
func New() *Client {
	baseURL := os.Getenv(baseURLEnv)
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	model := os.Getenv(modelEnv)
	if model == "" {
		model = defaultModel
	}
	return &Client{
		baseURL:    baseURL,
		model:      model,
		numPredict: envInt(numPredictEnv, defaultNumPredict),
	}
}

// Complete builds one consolidated prompt from the full conversation context,
// sends it to Ollama /api/generate, and returns a text-only Response for
// the runner's ParseCall fallback path.
func (c *Client) Complete(ctx *chat.ContextManager) (*chat.Response, error) {
	prompt := buildPrompt(ctx)
	body, err := json.Marshal(map[string]interface{}{
		"model":  c.model,
		"prompt": prompt,
		"format": "json",
		"stream": false,
		"options": map[string]interface{}{
			"num_predict": c.numPredict,
			"temperature": 0,
		},
	})
	if err != nil {
		return nil, err
	}

	url := c.baseURL + "/api/generate"
	resp, err := http.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("ollama: request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("ollama api %s: %s", resp.Status, string(b))
	}

	var result struct {
		Response string `json:"response"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("ollama: decode response: %w", err)
	}
	text := strings.TrimSpace(result.Response)
	if text == "" {
		return nil, fmt.Errorf("ollama: empty response from model")
	}
	return chat.TextResponse(text), nil
}

const ollamaPromptSuffix = `
CRITICAL — read carefully:
- Do NOT call "done" until the ENTIRE task is fully complete.
- A task like "create a file about the project" requires MULTIPLE steps:
  1. First explore: list_directory, read_file on key files (package.json, README, source files, configs).
  2. Compose the file content in your head from what you read.
  3. Call write_file (or edit_file) with that content. There is NO "synthesize_content" or "synthesize" tool — use only tools from the list above.
  4. Only after the file is written, call done.
- NEVER write generic placeholder content. Always base file content on actual project data you read.
- NEVER call done right after list_directory or a single read — that means you stopped too early.
- Each response is ONE tool call. The system will show you the result, then you choose the NEXT tool.
- Your reply must be exactly one JSON object and nothing else. No code blocks, no raw file content, no markdown. Example: {"tool": "write_file", "params": {"path": "CODARA.md", "content": "# Title\n\n..."}}. After a successful write_file, reply with {"tool": "done", "params": {"summary": "..."}}.
`

func buildPrompt(ctx *chat.ContextManager) string {
	var b strings.Builder
	b.WriteString(ctx.System())
	b.WriteString(ollamaPromptSuffix)
	b.WriteString("\n---\n\nConversation (reply with exactly one JSON object: {\"tool\": \"<name>\", \"params\": {...}} or {\"tool\": \"done\", \"params\": {\"summary\": \"...\"}}):\n\n")
	for _, m := range ctx.Messages() {
		switch m.Role {
		case "user":
			b.WriteString("User: ")
		case "assistant":
			b.WriteString("Assistant: ")
		default:
			b.WriteString(m.Role)
			b.WriteString(": ")
		}
		b.WriteString(m.TextContent())
		b.WriteString("\n\n")
	}
	b.WriteString("Assistant: ")
	return b.String()
}

func envInt(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return fallback
	}
	return n
}

// Call is a convenience wrapper.
func Call(ctx *chat.ContextManager) (*chat.Response, error) {
	return New().Complete(ctx)
}
