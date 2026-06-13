package generate

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	backlogcommand "naokiagents/service/core/application/errors/backlogcommand"
	"naokiagents/service/core/application/usecases/projects/capabilities/backlog/generate/library"
	"naokiagents/service/core/domain/backlog"
	"naokiagents/service/core/ports/output"
)

const (
	generateMaxTokens = 4096
	maxDescriptionLen = 2000
)

// llmBacklogTask mirrors the JSON shape the LLM returns for a task.
type llmBacklogTask struct {
	ID              string `json:"id"`
	Title           string `json:"title"`
	Tech            string `json:"tech"`
	Priority        string `json:"priority"`
	EstimateTickets int    `json:"estimate_tickets"`
}

type llmBacklogSection struct {
	ID       string           `json:"id"`
	Title    string           `json:"title"`
	Icon     string           `json:"icon"`
	Children []llmBacklogTask `json:"children"`
}

type llmStoryItem struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

type llmStorySection struct {
	ID       string         `json:"id"`
	Title    string         `json:"title"`
	Children []llmStoryItem `json:"children"`
}

type llmRouteItem struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type llmRouteSection struct {
	ID       string         `json:"id"`
	Title    string         `json:"title"`
	Children []llmRouteItem `json:"children"`
}

type llmBacklogResponse struct {
	Backlog []llmBacklogSection `json:"backlog"`
	Stories []llmStorySection   `json:"stories"`
	Routes  []llmRouteSection   `json:"routes"`
}

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if strings.TrimSpace(cmd.Name) == "" {
		return Response{}, fmt.Errorf("%w", backlogcommand.ErrNameRequired)
	}
	if len(cmd.Description) > maxDescriptionLen {
		return Response{}, fmt.Errorf("%w", backlogcommand.ErrDescriptionTooLong)
	}

	pt := cmd.ProductType
	if pt == "" {
		pt = backlog.ProductTypeWeb
	}

	desc := cmd.Description
	if strings.TrimSpace(desc) == "" {
		desc = "No description provided. Generate a reasonable backlog based on the app name."
	}

	userContent := fmt.Sprintf("App name: %s\n\nDescription: %s", cmd.Name, desc)

	result, err := uc.llm.Complete(ctx, []output.LLMMessage{
		{Role: output.LLMRoleSystem, Content: library.BuildSystemPrompt(pt)},
		{Role: output.LLMRoleUser, Content: userContent},
	}, output.LLMCompleteOptions{
		Model:     uc.model,
		MaxTokens: generateMaxTokens,
	})
	if err != nil {
		return Response{}, fmt.Errorf("llm complete: %w", err)
	}

	text := strings.TrimSpace(result.Content)
	// Strip accidental markdown fences the model may emit.
	if strings.HasPrefix(text, "```") {
		text = strings.TrimPrefix(text, "```json")
		text = strings.TrimPrefix(text, "```")
		if idx := strings.LastIndex(text, "```"); idx != -1 {
			text = text[:idx]
		}
		text = strings.TrimSpace(text)
	}

	var raw llmBacklogResponse
	if err := json.Unmarshal([]byte(text), &raw); err != nil {
		return Response{}, fmt.Errorf("parse backlog response: %w", err)
	}

	return Response{Backlog: toDomain(raw, pt)}, nil
}

func toDomain(raw llmBacklogResponse, pt backlog.ProductType) backlog.Backlog {
	sections := make([]backlog.BacklogSection, 0, len(raw.Backlog))
	for _, s := range raw.Backlog {
		tasks := make([]backlog.BacklogTask, 0, len(s.Children))
		for _, t := range s.Children {
			est := t.EstimateTickets
			if est < 1 {
				est = 1
			}
			tasks = append(tasks, backlog.BacklogTask{
				ID:              t.ID,
				Title:           t.Title,
				Tech:            t.Tech,
				Priority:        backlog.Priority(t.Priority),
				EstimateTickets: est,
			})
		}
		sections = append(sections, backlog.BacklogSection{
			ID:       s.ID,
			Title:    s.Title,
			Icon:     s.Icon,
			Children: tasks,
		})
	}

	stories := make([]backlog.StorySection, 0, len(raw.Stories))
	for _, s := range raw.Stories {
		items := make([]backlog.StoryItem, 0, len(s.Children))
		for _, i := range s.Children {
			items = append(items, backlog.StoryItem{
				ID:          i.ID,
				Title:       i.Title,
				Description: i.Description,
			})
		}
		stories = append(stories, backlog.StorySection{
			ID:       s.ID,
			Title:    s.Title,
			Children: items,
		})
	}

	routes := make([]backlog.RouteSection, 0, len(raw.Routes))
	for _, s := range raw.Routes {
		items := make([]backlog.RouteItem, 0, len(s.Children))
		for _, i := range s.Children {
			items = append(items, backlog.RouteItem{
				ID:    i.ID,
				Title: i.Title,
			})
		}
		routes = append(routes, backlog.RouteSection{
			ID:       s.ID,
			Title:    s.Title,
			Children: items,
		})
	}

	return backlog.Backlog{
		ProductType: pt,
		Sections:    sections,
		Stories:     stories,
		Routes:      routes,
	}
}
