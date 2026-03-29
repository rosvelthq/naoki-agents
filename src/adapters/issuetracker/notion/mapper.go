package notion

import (
	"strings"
	"time"

	"naokiagents/core/domain/issue"
	notion "naokiagents/infrastructure/notion"
)

// mapPageToIssue maps a Notion page to a domain issue. descriptionFromAPI is
// the description fetched via GetPageProperty when the page's rich_text property
// is omitted in the API response; if non-empty it overrides property/blocks.
func mapPageToIssue(page notion.Page, blocks []notion.Block, comments []notion.Comment, descriptionFromAPI string, cfg Config) issue.Issue {
	desc := descriptionFromAPI
	if desc == "" {
		desc = extractDescription(page, blocks, cfg)
	}
	iss := issue.Issue{
		ExternalID:  page.ID,
		Title:       extractTitle(page, cfg.TitleProperty),
		Description: desc,
		Status:      mapStatus(extractSelect(page, cfg.StatusProperty), cfg),
		Priority:    mapPriority(extractSelect(page, cfg.PriorityProperty), cfg),
		DueDate:     extractDueDate(page, cfg.DueDateProperty),
		Assignee:    extractAssignee(page, cfg.AssigneeProperty),
		Comments:    mapComments(comments),
		Source:      "notion",
		SourceURL:   page.URL,
	}
	return iss
}

func mapStatus(val string, cfg Config) issue.Status {
	if s, ok := cfg.StatusMap[val]; ok {
		return s
	}
	return issue.StatusBacklog
}

func mapPriority(val string, cfg Config) issue.Priority {
	if p, ok := cfg.PriorityMap[val]; ok {
		return p
	}
	return issue.PriorityMedium
}

func mapComments(comments []notion.Comment) []issue.Comment {
	out := make([]issue.Comment, len(comments))
	for i, c := range comments {
		out[i] = issue.Comment{
			Author:    c.CreatedBy.Name,
			Body:      richTextToPlain(c.RichText),
			CreatedAt: c.CreatedTime,
		}
	}
	return out
}

func blocksToMarkdown(blocks []notion.Block) string {
	var sb strings.Builder
	for _, b := range blocks {
		switch b.Type {
		case "paragraph":
			if b.Paragraph != nil {
				sb.WriteString(richTextToPlain(b.Paragraph.RichText))
				sb.WriteString("\n\n")
			}
		case "heading_1":
			if b.Heading1 != nil {
				sb.WriteString("# ")
				sb.WriteString(richTextToPlain(b.Heading1.RichText))
				sb.WriteString("\n\n")
			}
		case "heading_2":
			if b.Heading2 != nil {
				sb.WriteString("## ")
				sb.WriteString(richTextToPlain(b.Heading2.RichText))
				sb.WriteString("\n\n")
			}
		case "heading_3":
			if b.Heading3 != nil {
				sb.WriteString("### ")
				sb.WriteString(richTextToPlain(b.Heading3.RichText))
				sb.WriteString("\n\n")
			}
		case "code":
			if b.Code != nil {
				sb.WriteString("```")
				sb.WriteString(b.Code.Language)
				sb.WriteString("\n")
				sb.WriteString(richTextToPlain(b.Code.RichText))
				sb.WriteString("\n```\n\n")
			}
		case "bulleted_list_item":
			if b.BulletedListItem != nil {
				sb.WriteString("- ")
				sb.WriteString(richTextToPlain(b.BulletedListItem.RichText))
				sb.WriteString("\n")
			}
		case "numbered_list_item":
			if b.NumberedListItem != nil {
				sb.WriteString("1. ")
				sb.WriteString(richTextToPlain(b.NumberedListItem.RichText))
				sb.WriteString("\n")
			}
		}
	}
	return strings.TrimSpace(sb.String())
}

func richTextToPlain(rt []notion.RichText) string {
	var sb strings.Builder
	for _, r := range rt {
		sb.WriteString(r.PlainText)
	}
	return sb.String()
}

func extractTitle(page notion.Page, prop string) string {
	if p, ok := page.Properties[prop]; ok && len(p.Title) > 0 {
		return richTextToPlain(p.Title)
	}
	return ""
}

// extractDescription returns the issue description: from the page's rich_text
// Description property if configured and non-empty, otherwise from page body blocks.
func extractDescription(page notion.Page, blocks []notion.Block, cfg Config) string {
	if cfg.DescriptionProperty != "" {
		if p, ok := page.Properties[cfg.DescriptionProperty]; ok && len(p.RichText) > 0 {
			return richTextToPlain(p.RichText)
		}
	}
	return blocksToMarkdown(blocks)
}

// propertyItemListToPlain concatenates plain_text from a "Retrieve a page property
// item" response (e.g. for rich_text). Use when the page response omits property content.
func propertyItemListToPlain(resp notion.PropertyItemListResponse) string {
	var sb strings.Builder
	for _, r := range resp.Results {
		if r.RichText != nil {
			sb.WriteString(r.RichText.PlainText)
		}
	}
	return sb.String()
}

func extractSelect(page notion.Page, prop string) string {
	p, ok := page.Properties[prop]
	if !ok {
		return ""
	}
	if p.Select != nil {
		return p.Select.Name
	}
	if p.Status != nil {
		return p.Status.Name
	}
	return ""
}

func extractAssignee(page notion.Page, prop string) string {
	if p, ok := page.Properties[prop]; ok && len(p.People) > 0 {
		return p.People[0].Name
	}
	return ""
}

func extractDueDate(page notion.Page, prop string) *time.Time {
	p, ok := page.Properties[prop]
	if !ok || p.Date == nil {
		return nil
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02"} {
		if t, err := time.Parse(layout, p.Date.Start); err == nil {
			return &t
		}
	}
	return nil
}

func buildStatusFilter(cfg Config, status string) *notion.DatabaseFilter {
	var filters []notion.PropertyFilter

	if cfg.AgentAssigneeValue != "" {
		filters = append(filters, notion.PropertyFilter{
			Property: cfg.AssigneeProperty,
			People:   &notion.PeopleFilter{Contains: cfg.AgentAssigneeValue},
		})
	}

	filters = append(filters, notion.PropertyFilter{
		Property: cfg.StatusProperty,
		Status:   &notion.StatusFilter{Equals: status},
	})

	return &notion.DatabaseFilter{And: filters}
}

func extractLabels(page notion.Page, cfg Config) []string {
	if cfg.LabelsProperty == "" {
		return nil
	}
	p, ok := page.Properties[cfg.LabelsProperty]
	if !ok {
		return nil
	}
	labels := make([]string, 0, len(p.MultiSelect))
	for _, opt := range p.MultiSelect {
		labels = append(labels, opt.Name)
	}
	return labels
}
