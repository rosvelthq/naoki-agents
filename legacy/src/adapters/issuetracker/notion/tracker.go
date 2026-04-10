package notion

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"naokiagents/core/domain/issue"
	"naokiagents/core/ports/output"
	notion "naokiagents/infrastructure/notion"
)

var _ output.IssueTracker = (*Tracker)(nil)

// Tracker implements output.IssueTracker using a Notion database.
type Tracker struct {
	client *notion.Client
	cfg    Config
}

// NewTracker creates a new Notion issue tracker adapter.
func NewTracker(client *notion.Client, cfg Config) *Tracker {
	return &Tracker{client: client, cfg: cfg}
}

func (t *Tracker) GetSchema(ctx context.Context, dashboardID string) (json.RawMessage, error) {
	db, err := t.client.GetDatabase(ctx, dashboardID)
	if err != nil {
		return nil, fmt.Errorf("get database: %w", err)
	}
	raw, err := json.Marshal(db.Properties)
	if err != nil {
		return nil, fmt.Errorf("marshal properties: %w", err)
	}
	return raw, nil
}

func (t *Tracker) FetchAssignedIssues(ctx context.Context, agentID string) ([]issue.Issue, error) {
	var allPages []notion.Page

	// Query for each processable status separately to work around
	// Notion's filter limitations (no top-level OR).
	for _, status := range t.cfg.ProcessableStatuses {
		filter := buildStatusFilter(t.cfg, status)
		pages, err := notion.Paginate(ctx, func(ctx context.Context, cursor *string) ([]notion.Page, bool, *string, error) {
			result, err := t.client.QueryDatabase(ctx, t.cfg.DatabaseID, notion.QueryDatabaseRequest{
				Filter:      filter,
				StartCursor: cursor,
			})
			if err != nil {
				return nil, false, nil, err
			}
			return result.Results, result.HasMore, result.NextCursor, nil
		})
		if err != nil {
			return nil, err
		}
		allPages = append(allPages, pages...)
	}

	// Deduplicate pages by ID (in case of overlapping queries).
	seen := make(map[string]bool)
	var issues []issue.Issue
	for _, page := range allPages {
		if seen[page.ID] {
			continue
		}
		seen[page.ID] = true
		desc := t.fetchDescriptionFromProperty(ctx, page)
		var blocks []notion.Block
		if desc == "" {
			// Description property is empty or unmapped; use page body (blocks) as description.
			var err error
			blocks, err = notion.Paginate(ctx, func(ctx context.Context, cursor *string) ([]notion.Block, bool, *string, error) {
				result, err := t.client.GetBlocks(ctx, page.ID, cursor)
				if err != nil {
					return nil, false, nil, err
				}
				return result.Results, result.HasMore, result.NextCursor, nil
			})
			if err != nil {
				log.Printf("[notion] GetBlocks page=%s: %v", page.ID, err)
			}
		}
		iss := mapPageToIssue(page, blocks, nil, desc, t.cfg)
		issues = append(issues, iss)
	}
	return issues, nil
}

func (t *Tracker) GetIssue(ctx context.Context, externalID string) (issue.Issue, error) {
	page, err := t.client.GetPage(ctx, externalID)
	if err != nil {
		return issue.Issue{}, err
	}

	blocks, err := notion.Paginate(ctx, func(ctx context.Context, cursor *string) ([]notion.Block, bool, *string, error) {
		result, err := t.client.GetBlocks(ctx, externalID, cursor)
		if err != nil {
			return nil, false, nil, err
		}
		return result.Results, result.HasMore, result.NextCursor, nil
	})
	if err != nil {
		return issue.Issue{}, err
	}

	comments, err := notion.Paginate(ctx, func(ctx context.Context, cursor *string) ([]notion.Comment, bool, *string, error) {
		result, err := t.client.ListComments(ctx, externalID, cursor)
		if err != nil {
			return nil, false, nil, err
		}
		return result.Results, result.HasMore, result.NextCursor, nil
	})
	if err != nil {
		return issue.Issue{}, err
	}

	desc := t.fetchDescriptionFromProperty(ctx, page)
	return mapPageToIssue(page, blocks, comments, desc, t.cfg), nil
}

// fetchDescriptionFromProperty fetches the description via "Retrieve a page property
// item" when configured. Notion often omits rich_text content in database/page responses.
func (t *Tracker) fetchDescriptionFromProperty(ctx context.Context, page notion.Page) string {
	if t.cfg.DescriptionProperty == "" {
		return ""
	}
	p, ok := page.Properties[t.cfg.DescriptionProperty]
	if !ok {
		return ""
	}
	resp, err := t.client.GetPageProperty(ctx, page.ID, p.ID)
	if err != nil {
		log.Printf("[notion] GetPageProperty page=%s prop=%q id=%q: %v", page.ID, t.cfg.DescriptionProperty, p.ID, err)
		return ""
	}
	return propertyItemListToPlain(resp)
}

func (t *Tracker) UpdateStatus(ctx context.Context, externalID string, status issue.Status) error {
	notionStatus, ok := t.cfg.ReverseStatusMap[status]
	if !ok {
		return fmt.Errorf("no Notion status mapping for %q", status)
	}
	prop := notion.Property{}
	if t.cfg.StatusPropertyType == "select" {
		prop.Select = &notion.SelectOption{Name: notionStatus}
	} else {
		prop.Status = &notion.SelectOption{Name: notionStatus}
	}
	return t.client.UpdatePage(ctx, externalID, notion.UpdatePageRequest{
		Properties: map[string]notion.Property{
			t.cfg.StatusProperty: prop,
		},
	})
}

func (t *Tracker) AddComment(ctx context.Context, externalID string, comment string) error {
	richText := []notion.RichText{
		{
			Type: "text",
			Text: &notion.TextContent{Content: comment},
		},
	}
	return t.client.CreateComment(ctx, externalID, richText)
}

func (t *Tracker) HasChanged(ctx context.Context, externalID string, since time.Time) (bool, error) {
	page, err := t.client.GetPage(ctx, externalID)
	if err != nil {
		return false, err
	}
	return page.LastEditedTime.After(since), nil
}

// GetLabels retrieves labels from the issue.
func (t *Tracker) GetLabels(ctx context.Context, externalID string) ([]string, error) {
	page, err := t.client.GetPage(ctx, externalID)
	if err != nil {
		return nil, err
	}
	return extractLabels(page, t.cfg), nil
}

// SetLabels replaces all labels on the issue.
func (t *Tracker) SetLabels(ctx context.Context, externalID string, labels []string) error {
	options := make([]notion.SelectOption, 0, len(labels))
	for _, label := range labels {
		options = append(options, notion.SelectOption{Name: label})
	}
	return t.client.UpdatePage(ctx, externalID, notion.UpdatePageRequest{
		Properties: map[string]notion.Property{
			t.cfg.LabelsProperty: {
				MultiSelect: options,
			},
		},
	})
}

// AddLabel adds a single label to the issue.
func (t *Tracker) AddLabel(ctx context.Context, externalID string, label string) error {
	existing, err := t.GetLabels(ctx, externalID)
	if err != nil {
		return err
	}
	for _, l := range existing {
		if l == label {
			return nil // already present
		}
	}
	return t.SetLabels(ctx, externalID, append(existing, label))
}

// RemoveLabel removes a single label from the issue.
func (t *Tracker) RemoveLabel(ctx context.Context, externalID string, label string) error {
	existing, err := t.GetLabels(ctx, externalID)
	if err != nil {
		return err
	}
	var filtered []string
	for _, l := range existing {
		if l != label {
			filtered = append(filtered, l)
		}
	}
	return t.SetLabels(ctx, externalID, filtered)
}

// CheckRelevance determines if changes since the given time are relevant for processing.
func (t *Tracker) CheckRelevance(ctx context.Context, externalID string, since time.Time) (issue.ChangeRelevance, error) {
	changed, err := t.HasChanged(ctx, externalID, since)
	if err != nil {
		return issue.RelevanceNone, err
	}
	if !changed {
		return issue.RelevanceNone, nil
	}
	// For now, treat all changes as substance changes.
	// Future: compare title/description/status to detect cosmetic vs substance changes.
	return issue.RelevanceSubstance, nil
}

// GetClarificationState retrieves the clarification state of the issue.
func (t *Tracker) GetClarificationState(ctx context.Context, externalID string) (issue.ClarificationState, error) {
	labels, err := t.GetLabels(ctx, externalID)
	if err != nil {
		return issue.ClarificationNone, err
	}
	for _, l := range labels {
		if l == "awaiting-clarification" {
			return issue.ClarificationPending, nil
		}
		if l == "clarification-received" {
			return issue.ClarificationReceived, nil
		}
	}
	return issue.ClarificationNone, nil
}

// RequestClarification posts questions to the issue and marks it as awaiting clarification.
func (t *Tracker) RequestClarification(ctx context.Context, externalID string, questions []string) error {
	var sb strings.Builder
	sb.WriteString("**Clarification needed:**\n\n")
	for i, q := range questions {
		sb.WriteString(fmt.Sprintf("%d. %s\n", i+1, q))
	}
	if err := t.AddComment(ctx, externalID, sb.String()); err != nil {
		return err
	}
	return t.AddLabel(ctx, externalID, "awaiting-clarification")
}
