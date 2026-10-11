package gemini

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"naokiagents/platform/llm"
)

// ToolResultRole encodes a tool-result message without widening the port.
func ToolResultRole(callID string) llm.Role {
	return llm.Role("tool:" + callID)
}

// toolCallID generates a stable, decodable ID for a Gemini function call.
// Format: "<name>:<index>" — the name is recoverable by splitting on the first ":".
func toolCallID(name string, index int) string {
	return fmt.Sprintf("%s:%d", name, index)
}

// nameFromCallID extracts the function name from a toolCallID.
func nameFromCallID(id string) string {
	if i := strings.Index(id, ":"); i >= 0 {
		return id[:i]
	}
	return id
}

// toAPIContents converts port messages to Gemini contents + system_instruction.
func toAPIContents(msgs []llm.Message) (systemInstruction *content, contents []content) {
	var sysParts []string

	for _, m := range msgs {
		role := string(m.Role)

		if m.Role == llm.RoleSystem {
			sysParts = append(sysParts, m.Content)
			continue
		}

		if id, ok := toolResultID(role); ok {
			funcName := nameFromCallID(id)
			response, _ := json.Marshal(map[string]string{"result": m.Content})
			p := part{
				FunctionResponse: &functionResp{
					Name:     funcName,
					Response: response,
				},
			}
			// Merge consecutive tool responses into one user content.
			if canMergeToolResponse(contents) {
				contents[len(contents)-1].Parts = append(contents[len(contents)-1].Parts, p)
			} else {
				contents = append(contents, content{Role: "user", Parts: []part{p}})
			}
			continue
		}

		apiRole := toAPIRole(m.Role)
		var parts []part

		if len(m.ContentParts) > 0 {
			for _, p := range m.ContentParts {
				switch p.Type {
				case "image":
					if p.ImageB64 != "" {
						parts = append(parts, part{InlineData: &inlineData{
							MimeType: p.MediaType,
							Data:     p.ImageB64,
						}})
					}
				default:
					if strings.TrimSpace(p.Text) != "" {
						parts = append(parts, part{Text: p.Text})
					}
				}
			}
		} else if m.Content != "" {
			parts = append(parts, part{Text: m.Content})
		}

		for _, tc := range m.ToolCalls {
			args := tc.Arguments
			if len(args) == 0 {
				args = json.RawMessage(`{}`)
			}
			parts = append(parts, part{
				FunctionCall: &functionCall{
					Name: tc.Name,
					Args: args,
				},
				ThoughtSignature: tc.ThoughtSignature,
			})
		}

		if len(parts) == 0 {
			parts = []part{{Text: ""}}
		}

		contents = append(contents, content{Role: apiRole, Parts: parts})
	}

	if len(sysParts) > 0 {
		combined := strings.Join(sysParts, "\n\n")
		systemInstruction = &content{Parts: []part{{Text: combined}}}
	}

	// Vertex reject requests with system_instruction alone — contents must be
	// non-empty. Seed a Continue turn when the conversation was system-only.
	if len(contents) == 0 {
		contents = []content{{Role: "user", Parts: []part{{Text: "Continue."}}}}
	}

	return systemInstruction, contents
}

// canMergeToolResponse reports whether the last content is a user turn composed
// entirely of functionResponse parts.
func canMergeToolResponse(cs []content) bool {
	if len(cs) == 0 {
		return false
	}
	last := cs[len(cs)-1]
	if last.Role != "user" {
		return false
	}
	for _, p := range last.Parts {
		if p.FunctionResponse == nil {
			return false
		}
	}
	return true
}

func toolResultID(role string) (string, bool) {
	const prefix = "tool:"
	if len(role) <= len(prefix) || role[:len(prefix)] != prefix {
		return "", false
	}
	return role[len(prefix):], true
}

func toAPIRole(r llm.Role) string {
	switch r {
	case llm.RoleUser:
		return "user"
	case llm.RoleAssistant:
		return "model"
	default:
		return string(r)
	}
}

func toAPITools(tools []llm.ToolSchema) []toolDecls {
	if len(tools) == 0 {
		return nil
	}
	decls := make([]funcDecl, len(tools))
	for i, t := range tools {
		schema := t.Schema
		if len(schema) == 0 {
			schema = json.RawMessage(`{"type":"object","properties":{}}`)
		}
		decls[i] = funcDecl{
			Name:        t.Name,
			Description: t.Description,
			Parameters:  schema,
		}
	}
	return []toolDecls{{FunctionDeclarations: decls}}
}

func fromCompleteResponse(resp generateResponse, model string) (llm.CompleteResult, error) {
	if len(resp.Candidates) == 0 {
		return llm.CompleteResult{}, errors.New("gemini: no candidates")
	}
	var text strings.Builder
	for _, p := range resp.Candidates[0].Content.Parts {
		if p.Text != "" {
			text.WriteString(p.Text)
		}
	}
	u := resp.UsageMetadata
	return llm.CompleteResult{
		Content: text.String(),
		Usage: llm.TokenUsage{
			Model:            model,
			PromptTokens:     u.PromptTokenCount,
			CompletionTokens: u.CandidatesTokenCount,
			TotalTokens:      u.TotalTokenCount,
		},
	}, nil
}

func fromSendResponse(resp generateResponse, model string) (llm.SendResponse, error) {
	if len(resp.Candidates) == 0 {
		return llm.SendResponse{}, errors.New("gemini: no candidates")
	}
	cand := resp.Candidates[0]

	var text strings.Builder
	var calls []llm.ToolCall

	for i, p := range cand.Content.Parts {
		if p.Text != "" {
			text.WriteString(p.Text)
		}
		if p.FunctionCall != nil {
			args := p.FunctionCall.Args
			if len(args) == 0 {
				args = json.RawMessage(`{}`)
			}
			calls = append(calls, llm.ToolCall{
				// Encode name into ID so tool responses can map back.
				ID:               toolCallID(p.FunctionCall.Name, i),
				Name:             p.FunctionCall.Name,
				Arguments:        args,
				ThoughtSignature: p.ThoughtSignature,
			})
		}
	}

	u := resp.UsageMetadata
	return llm.SendResponse{
		Content:      text.String(),
		ToolCalls:    calls,
		FinishReason: fromAPIFinishReason(cand.FinishReason, len(calls) > 0),
		Usage: llm.TokenUsage{
			Model:            model,
			PromptTokens:     u.PromptTokenCount,
			CompletionTokens: u.CandidatesTokenCount,
			TotalTokens:      u.TotalTokenCount,
		},
	}, nil
}

func fromAPIFinishReason(s string, hasToolCalls bool) llm.FinishReason {
	if hasToolCalls {
		return llm.FinishToolUse
	}
	switch s {
	case "STOP":
		return llm.FinishStop
	case "MAX_TOKENS":
		return llm.FinishLength
	case "SAFETY", "RECITATION":
		return llm.FinishRefusal
	case "TOOL_CALLS", "FUNCTION_CALL":
		return llm.FinishToolUse
	default:
		return llm.FinishStop
	}
}

func errf(sentinel error, format string, args ...any) error {
	return fmt.Errorf(format+": %w", append(args, sentinel)...)
}
