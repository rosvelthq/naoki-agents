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

// formatTechSkill renders a trailing clause naming the research-driven tech-stack
// skill when one was minted, or an empty string so the sentence reads naturally.
func formatTechSkill(name string) string {
	if name = strings.TrimSpace(name); name == "" {
		return ""
	}
	return fmt.Sprintf(" and a tech-stack mastery skill %q", name)
}

// formatLinkedMCPServers renders a trailing clause naming the MCP connections
// linked to the new project, or an empty string when none were linked (so the
// sentence reads naturally without them).
func formatLinkedMCPServers(names []string) string {
	linked := make([]string, 0, len(names))
	for _, name := range names {
		if name = strings.TrimSpace(name); name != "" {
			linked = append(linked, name)
		}
	}
	if len(linked) == 0 {
		return ""
	}
	return fmt.Sprintf(", linked MCP connection(s) %s to the project", strings.Join(linked, ", "))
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

type cardRepository struct {
	Name         string `json:"name"`
	Role         string `json:"role,omitempty"`
	Description  string `json:"description,omitempty"`
	ProductType  string `json:"product_type,omitempty"`
	TemplateHint string `json:"template_hint,omitempty"`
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
	Repositories   []cardRepository    `json:"repositories,omitempty"`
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

// ── Extended design-style picker card ────────────────────────────────────────

type designStyleSectionOptionCard struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Default bool   `json:"default,omitempty"`
}

type designStyleSectionCard struct {
	ID      string                         `json:"id"`
	Label   string                         `json:"label"`
	Options []designStyleSectionOptionCard `json:"options"`
}

type designStyleExtendedCard struct {
	Card     string                   `json:"card"`
	Sections []designStyleSectionCard `json:"sections"`
}

// designStyleExtendedCardPayload builds the extended style picker with
// visual_style, color_mood, and density sections.
func designStyleExtendedCardPayload() (string, error) {
	card := designStyleExtendedCard{
		Card: "design_style_extended",
		Sections: []designStyleSectionCard{
			{
				ID:    "visual_style",
				Label: "Visual style",
				Options: []designStyleSectionOptionCard{
					{Key: "minimal", Label: "Minimal", Default: true},
					{Key: "neobrutalism", Label: "Neobrutalism"},
					{Key: "glassmorphism", Label: "Glassmorphism"},
					{Key: "retro", Label: "Retro"},
					{Key: "corporate", Label: "Corporate"},
				},
			},
			{
				ID:    "color_mood",
				Label: "Color mood",
				Options: []designStyleSectionOptionCard{
					{Key: "neutral", Label: "Neutral", Default: true},
					{Key: "vibrant", Label: "Vibrant"},
					{Key: "dark", Label: "Dark"},
					{Key: "pastel", Label: "Pastel"},
				},
			},
			{
				ID:    "density",
				Label: "Information density",
				Options: []designStyleSectionOptionCard{
					{Key: "comfortable", Label: "Comfortable", Default: true},
					{Key: "compact", Label: "Compact"},
					{Key: "spacious", Label: "Spacious"},
				},
			},
		},
	}
	payload, err := json.Marshal(card)
	if err != nil {
		return "", err
	}
	return string(payload), nil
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
func backlogCard(name, description string, b backlog.Backlog, clarifications []createbacklog.Clarification, repositories []createbacklog.PlannedRepository) (string, error) {
	card := planBacklogCard{
		Card:           "plan_backlog",
		Name:           name,
		Description:    description,
		ProductType:    string(b.ProductType),
		Sections:       make([]cardSection, 0, len(b.Sections)),
		Stories:        make([]cardStorySection, 0, len(b.Stories)),
		Routes:         make([]cardRouteSection, 0, len(b.Routes)),
		Clarifications: make([]cardClarification, 0, len(clarifications)),
		Repositories:   make([]cardRepository, 0, len(repositories)),
	}
	for _, c := range clarifications {
		card.Clarifications = append(card.Clarifications, cardClarification{Question: c.Question, Answer: c.Answer})
	}
	for _, repo := range repositories {
		card.Repositories = append(card.Repositories, cardRepository{
			Name:         repo.Name,
			Role:         repo.Role,
			Description:  repo.Description,
			ProductType:  repo.ProductType,
			TemplateHint: repo.TemplateHint,
		})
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
