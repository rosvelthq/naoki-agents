// Package multirepo wraps multiple per-repository ToolProviders, letting
// the agent switch between repositories at runtime via virtual tools.
package multirepo

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"naokiagents/core/domain/tool"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

var _ output.ToolProvider = (*Provider)(nil)

// RepoEntry holds a per-repository tool provider and its metadata.
type RepoEntry struct {
	Provider output.ToolProvider
	Label    string // human-readable, e.g. "naoki-test-1 (github.com/org/frontend)"
	Path     string // worktree path
}

// Provider multiplexes tool calls across several repositories.
// It exposes two extra tools: switch_repository and list_repositories.
type Provider struct {
	repos      map[string]RepoEntry // repoID → entry
	activeRepo string
	mu         sync.RWMutex
}

// New creates a Provider. The first repo in iteration order becomes active.
func New(repos map[string]RepoEntry, defaultRepoID string) *Provider {
	active := defaultRepoID
	if _, ok := repos[active]; !ok {
		// Fallback to first entry
		for id := range repos {
			active = id
			break
		}
	}
	return &Provider{
		repos:      repos,
		activeRepo: active,
	}
}

// ActiveRepoID returns the currently active repository ID.
func (p *Provider) ActiveRepoID() string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.activeRepo
}

// Execute dispatches tool calls. switch_repository and list_repositories are
// handled internally; all other calls go to the active repo's provider.
func (p *Provider) Execute(ctx context.Context, toolName string, args json.RawMessage) (ports.ToolResult, error) {
	switch toolName {
	case "switch_repository":
		return p.executeSwitchRepository(args)
	case "list_repositories":
		return p.executeListRepositories()
	default:
		p.mu.RLock()
		entry, ok := p.repos[p.activeRepo]
		p.mu.RUnlock()
		if !ok {
			return ports.ToolResult{}, fmt.Errorf("no active repository")
		}
		return entry.Provider.Execute(ctx, toolName, args)
	}
}

// ListTools returns the active repo's tools plus the two virtual tools.
func (p *Provider) ListTools() []tool.Tool {
	p.mu.RLock()
	entry, ok := p.repos[p.activeRepo]
	p.mu.RUnlock()

	var tools []tool.Tool
	if ok {
		tools = append(tools, entry.Provider.ListTools()...)
	}
	tools = append(tools, virtualTools()...)
	return tools
}

func virtualTools() []tool.Tool {
	return []tool.Tool{
		{
			Name: "switch_repository",
			Description: "Switch the active repository. All subsequent file and git " +
				"operations will target this repository. Use list_repositories to see available options.",
			Parameters: tool.NewParameterSchema(json.RawMessage(`{
				"type": "object",
				"properties": {
					"repository_id": {
						"type": "string",
						"description": "The repository ID to switch to"
					}
				},
				"required": ["repository_id"]
			}`)),
		},
		{
			Name:        "list_repositories",
			Description: "List all available repositories and which one is currently active.",
			Parameters:  tool.NewParameterSchema(json.RawMessage(`{"type": "object", "properties": {}}`)),
		},
	}
}

func (p *Provider) executeSwitchRepository(args json.RawMessage) (ports.ToolResult, error) {
	var params struct {
		RepositoryID string `json:"repository_id"`
	}
	if err := json.Unmarshal(args, &params); err != nil {
		return ports.ToolResult{
			Success: false,
			Error:   fmt.Sprintf("invalid arguments: %v", err),
		}, nil
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	entry, ok := p.repos[params.RepositoryID]
	if !ok {
		var ids []string
		for id := range p.repos {
			ids = append(ids, id)
		}
		return ports.ToolResult{
			Success: false,
			Error:   fmt.Sprintf("unknown repository %q; available: %s", params.RepositoryID, strings.Join(ids, ", ")),
		}, nil
	}

	p.activeRepo = params.RepositoryID
	return ports.ToolResult{
		Success: true,
		Output:  fmt.Sprintf("Switched to repository %s (%s)", params.RepositoryID, entry.Label),
	}, nil
}

func (p *Provider) executeListRepositories() (ports.ToolResult, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()

	var sb strings.Builder
	sb.WriteString("Repositories:\n")
	for id, entry := range p.repos {
		marker := "  "
		if id == p.activeRepo {
			marker = "* "
		}
		fmt.Fprintf(&sb, "  %s[%s] %s — %s\n", marker, id, entry.Label, entry.Path)
	}
	return ports.ToolResult{
		Success: true,
		Output:  sb.String(),
	}, nil
}
