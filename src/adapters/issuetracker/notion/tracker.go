package notion

import (
	"context"
	"fmt"
	"log"
	"time"

	"naokiagents/core/domain/issue"
	"naokiagents/core/ports"
	notion "naokiagents/infrastructure/notion"
)

var _ ports.IssueTracker = (*Tracker)(nil)

// Tracker implements ports.IssueTracker using a Notion database.
type Tracker struct {
	client *notion.Client
	cfg    Config
}

// NewTracker creates a new Notion issue tracker adapter.
func NewTracker(client *notion.Client, cfg Config) *Tracker {
	return &Tracker{client: client, cfg: cfg}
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
			// Description property is empty; use page body (blocks) as description
			blocks, _ = notion.Paginate(ctx, func(ctx context.Context, cursor *string) ([]notion.Block, bool, *string, error) {
				result, err := t.client.GetBlocks(ctx, page.ID, cursor)
				if err != nil {
					return nil, false, nil, err
				}
				return result.Results, result.HasMore, result.NextCursor, nil
			})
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
	return t.client.UpdatePage(ctx, externalID, notion.UpdatePageRequest{
		Properties: map[string]notion.Property{
			t.cfg.StatusProperty: {
				Status: &notion.SelectOption{Name: notionStatus},
			},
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
