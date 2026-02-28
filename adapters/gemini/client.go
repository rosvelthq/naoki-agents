package gemini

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
	baseURL       = "https://generativelanguage.googleapis.com/v1beta"
	defaultModel  = "gemini-3-flash-preview"
	maxTokens     = 4096
	apiKeyEnv     = "GEMINI_API_KEY"
	modelEnv      = "GEMINI_MODEL"
)

// geminiContent is one turn in the conversation.
type geminiContent struct {
	Role  string      `json:"role"` // "user" or "model"
	Parts []geminiPart `json:"parts"`
}

type geminiPart struct {
	Text string `json:"text"`
}

type geminiRequest struct {
	Contents          []geminiContent `json:"contents"`
	SystemInstruction *struct {
		Parts []geminiPart `json:"parts"`
	} `json:"systemInstruction,omitempty"`
	GenerationConfig *geminiGenConfig `json:"generationConfig,omitempty"`
}

type geminiGenConfig struct {
	MaxOutputTokens int `json:"maxOutputTokens"`
}

type geminiResponse struct {
	Candidates []struct {
		Content struct {
			Parts []geminiPart `json:"parts"`
		} `json:"content"`
	} `json:"candidates"`
}

// Client is the Gemini adapter implementing ports.CompletionPort.
type Client struct {
	apiKey string
	model  string
}

// New returns a Gemini completion adapter.
func New() *Client {
	model := strings.TrimSpace(os.Getenv(modelEnv))
	if model == "" {
		model = defaultModel
	}
	return &Client{
		apiKey: os.Getenv(apiKeyEnv),
		model:  model,
	}
}

// Complete sends the context to Gemini and returns the model text (implements ports.CompletionPort).
func (c *Client) Complete(ctx *domain.ContextManager) (string, error) {
	if c.apiKey == "" {
		return "", fmt.Errorf("%s not set", apiKeyEnv)
	}
	contents := buildContents(ctx)
	body := geminiRequest{
		Contents: contents,
		SystemInstruction: &struct {
			Parts []geminiPart `json:"parts"`
		}{Parts: []geminiPart{{Text: ctx.System()}}},
		GenerationConfig: &geminiGenConfig{MaxOutputTokens: maxTokens},
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	url := baseURL + "/models/" + c.model + ":generateContent"
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", c.apiKey)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("gemini api %s: %s", resp.Status, string(b))
	}

	var out geminiResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	if len(out.Candidates) == 0 || len(out.Candidates[0].Content.Parts) == 0 {
		return "", fmt.Errorf("gemini: empty response")
	}
	var text strings.Builder
	for _, p := range out.Candidates[0].Content.Parts {
		text.WriteString(p.Text)
	}
	return text.String(), nil
}

func buildContents(ctx *domain.ContextManager) []geminiContent {
	msgs := ctx.Messages()
	out := make([]geminiContent, 0, len(msgs))
	for _, m := range msgs {
		role := "user"
		if m.Role == "assistant" {
			role = "model"
		}
		out = append(out, geminiContent{
			Role:  role,
			Parts: []geminiPart{{Text: m.Content}},
		})
	}
	return out
}

// Call sends the current context to Gemini and returns the model text (convenience; uses default client).
func Call(ctx *domain.ContextManager) (string, error) {
	return New().Complete(ctx)
}
