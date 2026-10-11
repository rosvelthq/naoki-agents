package generate

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	backlogcommand "naokiagents/service/core/application/errors/backlogcommand"
	"naokiagents/service/core/application/usecases/projects/capabilities/backlog/generate/library"
	"naokiagents/service/core/domain/backlog"
	"naokiagents/service/core/domain/llmusage"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
)

const (
	generateMaxTokens = 6144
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

	attr := llmusage.Attribution{
		OrganizationID: input.OrganizationIDFromContext(ctx),
		TurnKind:       llmusage.TurnKindBacklogGeneration,
		PlateKind:      llmusage.PlateUnknown,
	}
	result, err := uc.completer.Complete(ctx, uc.llm, attr, []output.LLMMessage{
		{Role: output.LLMRoleSystem, Content: library.BuildSystemPrompt(pt)},
		{Role: output.LLMRoleUser, Content: userContent},
	}, output.LLMCompleteOptions{
		Model:     uc.model,
		MaxTokens: generateMaxTokens,
	})
	if err != nil {
		return Response{}, fmt.Errorf("llm complete: %w", err)
	}

	var raw llmBacklogResponse
	if err := parseBacklogResponse(result.Content, &raw); err != nil {
		if !isTruncatedBacklogResponse(err) {
			return Response{}, fmt.Errorf("parse backlog response: %w", err)
		}
		retry, retryErr := uc.completer.Complete(ctx, uc.llm, attr, []output.LLMMessage{
			{Role: output.LLMRoleSystem, Content: library.BuildCompactRetrySystemPrompt(pt)},
			{Role: output.LLMRoleUser, Content: userContent},
		}, output.LLMCompleteOptions{
			Model:     uc.model,
			MaxTokens: generateMaxTokens,
		})
		if retryErr != nil {
			return Response{}, fmt.Errorf("retry backlog generation after truncated response: %w", retryErr)
		}
		if retryParseErr := parseBacklogResponse(retry.Content, &raw); retryParseErr != nil {
			return Response{}, fmt.Errorf("parse backlog response after compact retry: %w", retryParseErr)
		}
	}

	return Response{Backlog: toDomain(raw, pt)}, nil
}

func parseBacklogResponse(s string, dest *llmBacklogResponse) error {
	body, err := extractJSONObject(s)
	if err != nil {
		return err
	}
	if err := json.Unmarshal([]byte(body), dest); err != nil {
		return err
	}
	return nil
}

func extractJSONObject(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", fmt.Errorf("empty response")
	}
	if strings.HasPrefix(s, "```") {
		if nl := strings.IndexByte(s, '\n'); nl >= 0 {
			s = s[nl+1:]
		}
		if end := strings.LastIndex(s, "```"); end >= 0 {
			s = s[:end]
		}
		s = strings.TrimSpace(s)
	}
	start := strings.IndexByte(s, '{')
	if start < 0 {
		return "", fmt.Errorf("no JSON object found")
	}
	depth := 0
	inStr := false
	esc := false
	for i := start; i < len(s); i++ {
		c := s[i]
		if inStr {
			if esc {
				esc = false
				continue
			}
			switch c {
			case '\\':
				esc = true
			case '"':
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return s[start : i+1], nil
			}
		}
	}
	return "", fmt.Errorf("unterminated JSON object")
}

func isTruncatedBacklogResponse(err error) bool {
	msg := err.Error()
	return strings.Contains(msg, "unexpected end of JSON input") || strings.Contains(msg, "unterminated JSON object")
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
