// Package assistanthelp exposes Rosvelt's public product FAQ to the assistant.
// It deliberately filters before returning anything: platform notes may also
// contain private agent guidance, which must never be put in a user-facing turn.
package assistanthelp

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"naokiagents/service/core/application/interfaces"
	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/service/core/application/library/tools/definition"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/domain/memory"
	"naokiagents/service/core/ports/output"
)

const (
	SearchName  = "naoki_help_search"
	ReadName    = "naoki_help_read"
	searchLimit = 6
	// topicsTTL bounds how stale the directory can be: platform notes only
	// change when an instance boots and runs the seeder.
	topicsTTL = 5 * time.Minute
)

var uuidShape = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

type Service struct {
	notes output.PlatformNoteReader
	now   func() time.Time

	mu       sync.Mutex
	topics   []memory.NoteRef
	topicsAt time.Time
}

var _ interfaces.AssistantHelpService = (*Service)(nil)

func NewService(notes output.PlatformNoteReader) *Service {
	if notes == nil {
		panic("assistanthelp: platform note reader is required")
	}
	return &Service{notes: notes, now: time.Now}
}

// Topics returns only active public FAQ notes addressed to the assistant.
// The reader intentionally includes private notes for NAOKIFILE, so visibility
// is checked after every lookup before a note can enter this surface.
// The directory is built once per topicsTTL, not on every assistant turn.
func (s *Service) Topics(ctx context.Context) ([]memory.NoteRef, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.topics != nil && s.now().Sub(s.topicsAt) < topicsTTL {
		return s.topics, nil
	}
	refs, err := s.notes.ListIndex(ctx, "assistant", nil)
	if err != nil {
		return nil, err
	}
	topics, err := s.publicFAQs(ctx, refs, 0)
	if err != nil {
		return nil, err
	}
	s.topics, s.topicsAt = topics, s.now()
	return topics, nil
}

func (s *Service) Search(ctx context.Context, query string) ([]memory.NoteRef, error) {
	refs, err := s.notes.Search(ctx, query, nil, searchLimit*3)
	if err != nil {
		return nil, err
	}
	return s.publicFAQs(ctx, refs, searchLimit)
}

func (s *Service) Read(ctx context.Context, id string) (*memory.PlatformNote, error) {
	if !uuidShape.MatchString(strings.TrimSpace(id)) {
		return nil, nil
	}
	note, err := s.notes.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if note == nil || note.Visibility != memory.VisibilityPublic || note.Kind != memory.PlatformFAQ || !forAssistant(note.Audience) {
		return nil, nil
	}
	return note, nil
}

func (s *Service) publicFAQs(ctx context.Context, refs []memory.NoteRef, limit int) ([]memory.NoteRef, error) {
	out := make([]memory.NoteRef, 0, len(refs))
	for _, ref := range refs {
		if ref.Kind != string(memory.PlatformFAQ) {
			continue
		}
		note, err := s.Read(ctx, ref.ID)
		if err != nil {
			return nil, err
		}
		if note == nil {
			continue
		}
		out = append(out, ref)
		if limit > 0 && len(out) == limit {
			break
		}
	}
	return out, nil
}

func forAssistant(audience []string) bool {
	for _, a := range audience {
		if a == "assistant" {
			return true
		}
	}
	return len(audience) == 0
}

func (s *Service) Tools() []agentloopsvc.Tool {
	return []agentloopsvc.Tool{&searchTool{s}, &readTool{s}}
}

type searchTool struct{ service *Service }

func (*searchTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{Name: SearchName, Description: "Search Rosvelt's public help topics: how Rosvelt itself works (projects, threads, previews, GitHub, MCP connections, publishing). Use it for a question about Rosvelt when the help topic directory in your instructions does not already name the right topic. Returns up to 6 lines '[id] Title'; open one with naoki_help_read. It does not search the organization's projects, tickets or threads, or the web.", Parameters: definition.ToolSchema{Type: definition.SchemaObject, Properties: map[string]*definition.ToolSchema{"query": {Type: definition.SchemaString, Description: "Words to look for in Rosvelt help topics."}}, Required: []string{"query"}, AdditionalProperties: definition.Ptr(false)}})
}

func (t *searchTool) Execute(ctx context.Context, call output.LLMToolCall) (agentlooptools.ToolOutput, error) {
	var args struct {
		Query string `json:"query"`
	}
	if err := json.Unmarshal(call.Arguments, &args); err != nil {
		return text(fmt.Sprintf("invalid arguments: %v", err)), nil
	}
	if strings.TrimSpace(args.Query) == "" {
		return text("query is required"), nil
	}
	refs, err := t.service.Search(ctx, args.Query)
	if err != nil {
		return text("Rosvelt help is unavailable right now"), nil
	}
	if len(refs) == 0 {
		return text("no help topics found"), nil
	}
	var b strings.Builder
	for _, ref := range refs {
		fmt.Fprintf(&b, "[%s] %s\n", ref.ID, oneLine(ref.Title))
	}
	return text(strings.TrimSuffix(b.String(), "\n")), nil
}

func (*searchTool) ToHumanString(call output.LLMToolCall) string { return SearchName }

type readTool struct{ service *Service }

func (*readTool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{Name: ReadName, Description: "Open one Rosvelt help topic by its id and return its title and full text. Ids come from naoki_help_search results or the help topic directory in your instructions. Only public help topics open; any other id returns \"not found\".", Parameters: definition.ToolSchema{Type: definition.SchemaObject, Properties: map[string]*definition.ToolSchema{"id": {Type: definition.SchemaString, Description: "Help topic UUID, as shown in square brackets."}}, Required: []string{"id"}, AdditionalProperties: definition.Ptr(false)}})
}

func (t *readTool) Execute(ctx context.Context, call output.LLMToolCall) (agentlooptools.ToolOutput, error) {
	var args struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(call.Arguments, &args); err != nil {
		return text(fmt.Sprintf("invalid arguments: %v", err)), nil
	}
	note, err := t.service.Read(ctx, args.ID)
	if err != nil {
		return text("Rosvelt help is unavailable right now"), nil
	}
	if note == nil {
		return text("not found"), nil
	}
	return text(fmt.Sprintf("[%s] %s\n\n%s", note.ID, oneLine(note.Title), note.Body)), nil
}

func (*readTool) ToHumanString(call output.LLMToolCall) string { return ReadName }

func text(s string) agentlooptools.ToolOutput {
	return agentlooptools.ToolOutput{Content: capOutput(s)}
}
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
func capOutput(s string) string {
	const max = 8 * 1024
	if len(s) <= max {
		return s
	}
	return s[:max-3] + "..."
}
