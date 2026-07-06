package assistantplan

import (
	"encoding/json"
	"fmt"
	"strings"

	createbacklog "naokiagents/service/core/application/usecases/projects/capabilities/backlog/create"
	"naokiagents/service/core/domain/backlog"
)

// validProductTypes are the product kinds the generator understands.
var validProductTypes = map[string]backlog.ProductType{
	"web":       backlog.ProductTypeWeb,
	"mobile":    backlog.ProductTypeMobile,
	"ios":       backlog.ProductTypeIOS,
	"android":   backlog.ProductTypeAndroid,
	"api":       backlog.ProductTypeAPI,
	"fullstack": backlog.ProductTypeFullstack,
	"desktop":   backlog.ProductTypeDesktop,
}

func parseProductType(s string) backlog.ProductType {
	if pt, ok := validProductTypes[strings.ToLower(strings.TrimSpace(s))]; ok {
		return pt
	}
	return backlog.ProductTypeWeb
}

func augmentDescription(description string, clarifications []createbacklog.Clarification) string {
	var sb strings.Builder
	sb.WriteString(strings.TrimSpace(description))
	lines := make([]string, 0, len(clarifications))
	for _, c := range clarifications {
		q := strings.TrimSpace(c.Question)
		a := strings.TrimSpace(c.Answer)
		if q == "" || a == "" {
			continue
		}
		lines = append(lines, fmt.Sprintf("- %s %s", q, a))
	}
	if len(lines) > 0 {
		sb.WriteString("\n\nClarifications confirmed with the user:\n")
		sb.WriteString(strings.Join(lines, "\n"))
	}
	return sb.String()
}

func formatSkillNames(skills []createbacklog.SkillRef) string {
	if len(skills) == 0 {
		return "none"
	}
	names := make([]string, 0, len(skills))
	for _, skill := range skills {
		name := strings.TrimSpace(skill.Name)
		if name == "" {
			continue
		}
		names = append(names, name)
	}
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}

// ── Editable-canvas card ─────────────────────────────────────────────────────
//
// The plan tool returns this JSON (tagged with card="plan_backlog") instead of
// plain text so the workbench can render an editable canvas. The backlog fields
// mirror the shape POST /v1/projects/from-backlog accepts, so the frontend can
// send the user-edited canvas straight to that endpoint to create the project.

type cardTask struct {
	ID              string `json:"id"`
	Title           string `json:"title"`
	Tech            string `json:"tech,omitempty"`
	Priority        string `json:"priority,omitempty"`
	EstimateTickets int    `json:"estimate_tickets,omitempty"`
}

type cardSection struct {
	ID       string     `json:"id"`
	Title    string     `json:"title"`
	Icon     string     `json:"icon,omitempty"`
	Children []cardTask `json:"children"`
}

type cardStory struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
}

type cardStorySection struct {
	ID       string      `json:"id"`
	Title    string      `json:"title"`
	Children []cardStory `json:"children"`
}

type cardRoute struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type cardRouteSection struct {
	ID       string      `json:"id"`
	Title    string      `json:"title"`
	Children []cardRoute `json:"children"`
}

type cardClarification struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

type planBacklogCard struct {
	Card           string              `json:"card"`
	Name           string              `json:"name"`
	Description    string              `json:"description,omitempty"`
	ProductType    string              `json:"product_type"`
	Sections       []cardSection       `json:"sections"`
	Stories        []cardStorySection  `json:"stories"`
	Routes         []cardRouteSection  `json:"routes"`
	Clarifications []cardClarification `json:"clarifications,omitempty"`
}

// ── Design-style picker card ─────────────────────────────────────────────────
//

type designStyleOptionCard struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
	Default     bool   `json:"default,omitempty"`
}

type designStyleCard struct {
	Card    string                  `json:"card"`
	Options []designStyleOptionCard `json:"options"`
}

// designStyleCardPayload serializes the style catalog as the design_style canvas.
func designStyleCardPayload() (string, error) {
	catalog := createbacklog.DesignStyleCatalog()
	card := designStyleCard{
		Card:    "design_style",
		Options: make([]designStyleOptionCard, 0, len(catalog)),
	}
	for _, o := range catalog {
		card.Options = append(card.Options, designStyleOptionCard{
			Key:         o.Key,
			Label:       o.Label,
			Description: o.Description,
			Default:     o.Default,
		})
	}
	payload, err := json.Marshal(card)
	if err != nil {
		return "", err
	}
	return string(payload), nil
}

// backlogCard serializes a generated backlog as the plan_backlog canvas payload.
func backlogCard(name, description string, b backlog.Backlog, clarifications []createbacklog.Clarification) (string, error) {
	card := planBacklogCard{
		Card:           "plan_backlog",
		Name:           name,
		Description:    description,
		ProductType:    string(b.ProductType),
		Sections:       make([]cardSection, 0, len(b.Sections)),
		Stories:        make([]cardStorySection, 0, len(b.Stories)),
		Routes:         make([]cardRouteSection, 0, len(b.Routes)),
		Clarifications: make([]cardClarification, 0, len(clarifications)),
	}
	for _, c := range clarifications {
		card.Clarifications = append(card.Clarifications, cardClarification{Question: c.Question, Answer: c.Answer})
	}
	for _, sec := range b.Sections {
		tasks := make([]cardTask, 0, len(sec.Children))
		for _, t := range sec.Children {
			tasks = append(tasks, cardTask{
				ID:              t.ID,
				Title:           t.Title,
				Tech:            t.Tech,
				Priority:        string(t.Priority),
				EstimateTickets: t.EstimateTickets,
			})
		}
		card.Sections = append(card.Sections, cardSection{
			ID:       sec.ID,
			Title:    sec.Title,
			Icon:     sec.Icon,
			Children: tasks,
		})
	}
	for _, sec := range b.Stories {
		items := make([]cardStory, 0, len(sec.Children))
		for _, st := range sec.Children {
			items = append(items, cardStory{ID: st.ID, Title: st.Title, Description: st.Description})
		}
		card.Stories = append(card.Stories, cardStorySection{ID: sec.ID, Title: sec.Title, Children: items})
	}
	for _, sec := range b.Routes {
		items := make([]cardRoute, 0, len(sec.Children))
		for _, rt := range sec.Children {
			items = append(items, cardRoute{ID: rt.ID, Title: rt.Title})
		}
		card.Routes = append(card.Routes, cardRouteSection{ID: sec.ID, Title: sec.Title, Children: items})
	}

	payload, err := json.Marshal(card)
	if err != nil {
		return "", err
	}
	return string(payload), nil
}
