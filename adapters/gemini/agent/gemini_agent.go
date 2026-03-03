package agent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"codara/core/lib/chat"
	"codara/core/lib/httpretry"
	"codara/core/lib/tools"
	"codara/core/ports"
)

var _ ports.Agent = (*Client)(nil)

const (
	baseURL      = "https://generativelanguage.googleapis.com/v1beta"
	defaultModel = "gemini-3-flash-preview"
	maxTokens    = 4096
	apiKeyEnv    = "GEMINI_API_KEY"
	modelEnv     = "GEMINI_MODEL"
)

// Client is the Gemini adapter with native function-calling support.
type Client struct {
	apiKey    string
	model     string
	toolSpecs []tools.Spec
}

// New returns a Gemini adapter with native function calling.
func New(specs []tools.Spec) *Client {
	model := strings.TrimSpace(os.Getenv(modelEnv))
	if model == "" {
		model = defaultModel
	}
	return &Client{
		apiKey:    os.Getenv(apiKeyEnv),
		model:     model,
		toolSpecs: specs,
	}
}

// Complete sends the context to Gemini with tool declarations and returns a structured Response.
// Retries automatically on 429 / 5xx via httpretry.
func (c *Client) Complete(ctx *chat.ContextManager) (*chat.Response, error) {
	if c.apiKey == "" {
		return nil, fmt.Errorf("%s not set", apiKeyEnv)
	}
	body, err := c.buildRequestBody(ctx)
	if err != nil {
		return nil, err
	}
	url := baseURL + "/models/" + c.model + ":generateContent"
	apiKey := c.apiKey
	resp, err := httpretry.Do(func() (*http.Request, error) {
		req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("x-goog-api-key", apiKey)
		return req, nil
	})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("gemini api %s: %s", resp.Status, string(b))
	}

	var apiResp geminiResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, err
	}
	return apiResp.toResponse()
}

// --- request serialization ---

type geminiContent struct {
	Role  string       `json:"role"`
	Parts []geminiPart `json:"parts"`
}

type geminiPart struct {
	Text             string                  `json:"text,omitempty"`
	FunctionCall     *geminiFunctionCall     `json:"functionCall,omitempty"`
	FunctionResponse *geminiFunctionResponse `json:"functionResponse,omitempty"`
}

type geminiFunctionCall struct {
	Name string                 `json:"name"`
	Args map[string]interface{} `json:"args,omitempty"`
}

type geminiFunctionResponse struct {
	Name     string                 `json:"name"`
	Response map[string]interface{} `json:"response"`
}

type geminiRequest struct {
	Contents          []geminiContent `json:"contents"`
	SystemInstruction *struct {
		Parts []geminiPart `json:"parts"`
	} `json:"systemInstruction,omitempty"`
	GenerationConfig *geminiGenConfig `json:"generationConfig,omitempty"`
	Tools            []geminiTool     `json:"tools,omitempty"`
}

type geminiGenConfig struct {
	MaxOutputTokens int `json:"maxOutputTokens"`
}

type geminiTool struct {
	FunctionDeclarations []geminiFuncDecl `json:"functionDeclarations"`
}

type geminiFuncDecl struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Parameters  map[string]interface{} `json:"parameters"`
}

func (c *Client) buildRequestBody(ctx *chat.ContextManager) ([]byte, error) {
	body := geminiRequest{
		Contents: buildContents(ctx),
		SystemInstruction: &struct {
			Parts []geminiPart `json:"parts"`
		}{Parts: []geminiPart{{Text: ctx.System()}}},
		GenerationConfig: &geminiGenConfig{MaxOutputTokens: maxTokens},
	}
	if len(c.toolSpecs) > 0 {
		body.Tools = specsToGeminiTools(c.toolSpecs)
	}
	return json.Marshal(body)
}

func buildContents(ctx *chat.ContextManager) []geminiContent {
	msgs := ctx.Messages()
	out := make([]geminiContent, 0, len(msgs))
	for _, m := range msgs {
		role := "user"
		if m.Role == "assistant" {
			role = "model"
		}
		out = append(out, geminiContent{
			Role:  role,
			Parts: chatPartsToGemini(m.Parts),
		})
	}
	return out
}

func chatPartsToGemini(parts []chat.Part) []geminiPart {
	out := make([]geminiPart, 0, len(parts))
	for _, p := range parts {
		switch p.Type {
		case "text":
			out = append(out, geminiPart{Text: p.Text})
		case "tool_use":
			out = append(out, geminiPart{
				FunctionCall: &geminiFunctionCall{
					Name: p.ToolName,
					Args: p.ToolInput,
				},
			})
		case "tool_result":
			out = append(out, geminiPart{
				FunctionResponse: &geminiFunctionResponse{
					Name: p.ToolName,
					Response: map[string]interface{}{
						"output":   p.ToolResultOutput,
						"is_error": p.ToolResultError,
					},
				},
			})
		}
	}
	return out
}

func specsToGeminiTools(specs []tools.Spec) []geminiTool {
	decls := make([]geminiFuncDecl, 0, len(specs))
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
		decls = append(decls, geminiFuncDecl{
			Name:        s.Name,
			Description: s.Description,
			Parameters:  schema,
		})
	}
	return []geminiTool{{FunctionDeclarations: decls}}
}

func jsonSchemaType(t string) string {
	switch t {
	case "integer":
		return "INTEGER"
	case "boolean":
		return "BOOLEAN"
	default:
		return "STRING"
	}
}

// --- response deserialization ---

type geminiResponse struct {
	Candidates []struct {
		Content struct {
			Parts []geminiResponsePart `json:"parts"`
		} `json:"content"`
		FinishReason string `json:"finishReason"`
	} `json:"candidates"`
}

type geminiResponsePart struct {
	Text         string               `json:"text,omitempty"`
	FunctionCall *geminiFunctionCall  `json:"functionCall,omitempty"`
}

func (r *geminiResponse) toResponse() (*chat.Response, error) {
	if len(r.Candidates) == 0 {
		return nil, fmt.Errorf("gemini: empty response (no candidates)")
	}
	cand := r.Candidates[0]
	parts := make([]chat.Part, 0, len(cand.Content.Parts))
	callIndex := 0
	for _, p := range cand.Content.Parts {
		if p.FunctionCall != nil {
			callIndex++
			id := fmt.Sprintf("call_%d", callIndex)
			parts = append(parts, chat.ToolUsePart(id, p.FunctionCall.Name, p.FunctionCall.Args))
		} else if p.Text != "" {
			parts = append(parts, chat.TextPart(p.Text))
		}
	}
	if len(parts) == 0 {
		return nil, fmt.Errorf("gemini: empty response (no content parts)")
	}

	stopReason := "end_turn"
	if cand.FinishReason == "STOP" {
		for _, p := range parts {
			if p.Type == "tool_use" {
				stopReason = "tool_use"
				break
			}
		}
	}
	return &chat.Response{Parts: parts, StopReason: stopReason}, nil
}

// Call sends the current context to Gemini and returns the structured response.
func Call(ctx *chat.ContextManager) (*chat.Response, error) {
	return New(nil).Complete(ctx)
}
