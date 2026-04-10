package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"naokiagents/core/application/usecases/issues/create"
	"naokiagents/core/application/usecases/issues/delete"
	"naokiagents/core/application/usecases/issues/get"
	"naokiagents/core/application/usecases/issues/list"
	"naokiagents/core/application/usecases/issues/nextprocessable"
	"naokiagents/core/application/usecases/issues/transition"
	"naokiagents/core/application/usecases/issues/update"
	"naokiagents/core/domain/issue"
	"naokiagents/core/ports/output"
)

// issueContext carries session info for issue commands.
type issueContext struct {
	repo       output.InternalIssueRepository
	eventStore output.IssueEventStore // optional; nil if not wired
	logger     output.Logger
}

func runIssueCommand(ctx context.Context, ictx issueContext, args []string) error {
	if len(args) == 0 {
		printIssueUsage()
		return nil
	}

	switch args[0] {
	case "create":
		return cmdIssueCreate(ctx, ictx, args[1:])
	case "list":
		return cmdIssueList(ctx, ictx, args[1:])
	case "get":
		return cmdIssueGet(ctx, ictx, args[1:])
	case "update":
		return cmdIssueUpdate(ctx, ictx, args[1:])
	case "transition":
		return cmdIssueTransition(ctx, ictx, args[1:])
	case "delete":
		return cmdIssueDelete(ctx, ictx, args[1:])
	case "next":
		return cmdIssueNext(ctx, ictx, args[1:])
	case "board":
		return cmdIssueBoard(ctx, ictx, args[1:])
	case "stats":
		return cmdIssueStats(ctx, ictx, args[1:])
	case "log":
		return cmdIssueLog(ctx, ictx, args[1:])
	default:
		return fmt.Errorf("unknown issue subcommand: %s", args[0])
	}
}

func printIssueUsage() {
	fmt.Println("Usage: naoki issue <command> [arguments]")
	fmt.Println()
	fmt.Println("Commands:")
	fmt.Println("  create --project P --title \"...\" [--priority high] [--labels bug,api]   Create a new issue")
	fmt.Println("  list --project P [--status todo] [--priority high] [--assignee agent]    List issues")
	fmt.Println("  get <id>                                                                 Show issue details")
	fmt.Println("  update <id> [--title \"...\"] [--priority ...] [--labels ...]              Update fields")
	fmt.Println("  transition <id> <status>                                                 Move to new status")
	fmt.Println("  delete <id>                                                              Remove an issue")
	fmt.Println("  next --project P                                                         Next processable issue")
	fmt.Println("  board --project P                                                        Kanban board view")
	fmt.Println("  stats --project P                                                        Project issue statistics")
	fmt.Println("  log --project P [--since 2d]                                             Recent activity log")
}

// ---------------------------------------------------------------------------
// create
// ---------------------------------------------------------------------------

func cmdIssueCreate(ctx context.Context, ictx issueContext, args []string) error {
	var projectID, title, description, priority, assignee, dueDate, source string
	var labels []string

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--project":
			i++
			if i < len(args) {
				projectID = args[i]
			}
		case "--title":
			i++
			if i < len(args) {
				title = args[i]
			}
		case "--description":
			i++
			if i < len(args) {
				description = args[i]
			}
		case "--priority":
			i++
			if i < len(args) {
				priority = args[i]
			}
		case "--assignee":
			i++
			if i < len(args) {
				assignee = args[i]
			}
		case "--labels":
			i++
			if i < len(args) {
				labels = strings.Split(args[i], ",")
			}
		case "--due-date":
			i++
			if i < len(args) {
				dueDate = args[i]
			}
		case "--source":
			i++
			if i < len(args) {
				source = args[i]
			}
		}
	}

	uc := createissue.NewCreateIssue(ictx.repo, ictx.logger)
	if ictx.eventStore != nil {
		uc.SetEventStore(ictx.eventStore)
	}
	iss, err := uc.Execute(ctx, createissue.Command{
		ProjectID:   projectID,
		Title:       title,
		Description: description,
		Priority:    priority,
		Labels:      labels,
		Assignee:    assignee,
		DueDate:     dueDate,
		Source:      source,
	})
	if err != nil {
		return err
	}

	return outputJSON(issueToJSON(iss))
}

// ---------------------------------------------------------------------------
// list
// ---------------------------------------------------------------------------

func cmdIssueList(ctx context.Context, ictx issueContext, args []string) error {
	var projectID, status, priority, assignee, label, sort, cursor, search string
	var limit int

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--project":
			i++
			if i < len(args) {
				projectID = args[i]
			}
		case "--status":
			i++
			if i < len(args) {
				status = args[i]
			}
		case "--priority":
			i++
			if i < len(args) {
				priority = args[i]
			}
		case "--assignee":
			i++
			if i < len(args) {
				assignee = args[i]
			}
		case "--label":
			i++
			if i < len(args) {
				label = args[i]
			}
		case "--sort":
			i++
			if i < len(args) {
				sort = args[i]
			}
		case "--cursor":
			i++
			if i < len(args) {
				cursor = args[i]
			}
		case "--limit":
			i++
			if i < len(args) {
				fmt.Sscanf(args[i], "%d", &limit)
			}
		case "--search":
			i++
			if i < len(args) {
				search = args[i]
			}
		}
	}

	uc := listissues.NewListIssues(ictx.repo)
	resp, err := uc.Execute(ctx, listissues.Command{
		ProjectID: projectID,
		Status:    status,
		Priority:  priority,
		Assignee:  assignee,
		Label:     label,
		Search:    search,
		Sort:      sort,
		Cursor:    cursor,
		Limit:     limit,
	})
	if err != nil {
		return err
	}

	items := make([]map[string]any, 0, len(resp.Issues))
	for _, iss := range resp.Issues {
		items = append(items, issueToJSON(iss))
	}

	out := map[string]any{"issues": items}
	if resp.NextCursor != "" {
		out["next_cursor"] = resp.NextCursor
	}
	return outputJSON(out)
}

// ---------------------------------------------------------------------------
// get
// ---------------------------------------------------------------------------

func cmdIssueGet(ctx context.Context, ictx issueContext, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("issue ID required")
	}

	uc := getissue.NewGetIssue(ictx.repo)
	iss, err := uc.Execute(ctx, args[0])
	if err != nil {
		return err
	}

	return outputJSON(issueToJSON(iss))
}

// ---------------------------------------------------------------------------
// update
// ---------------------------------------------------------------------------

func cmdIssueUpdate(ctx context.Context, ictx issueContext, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("issue ID required")
	}
	issueID := args[0]

	cmd := updateissue.Command{IssueID: issueID}
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--title":
			i++
			if i < len(args) {
				cmd.Title = &args[i]
			}
		case "--description":
			i++
			if i < len(args) {
				cmd.Description = &args[i]
			}
		case "--priority":
			i++
			if i < len(args) {
				cmd.Priority = &args[i]
			}
		case "--assignee":
			i++
			if i < len(args) {
				cmd.Assignee = &args[i]
			}
		case "--labels":
			i++
			if i < len(args) {
				labels := strings.Split(args[i], ",")
				cmd.Labels = labels
			}
		case "--due-date":
			i++
			if i < len(args) {
				cmd.DueDate = &args[i]
			}
		}
	}

	uc := updateissue.NewUpdateIssue(ictx.repo, ictx.logger)
	iss, err := uc.Execute(ctx, cmd)
	if err != nil {
		return err
	}

	return outputJSON(issueToJSON(iss))
}

// ---------------------------------------------------------------------------
// transition
// ---------------------------------------------------------------------------

func cmdIssueTransition(ctx context.Context, ictx issueContext, args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: naoki issue transition <id> <status>")
	}

	uc := transitionstatus.NewTransitionStatus(ictx.repo, ictx.logger)
	if ictx.eventStore != nil {
		uc.SetEventStore(ictx.eventStore)
	}
	result, err := uc.Execute(ctx, transitionstatus.Command{
		IssueID:   args[0],
		NewStatus: args[1],
	})
	if err != nil {
		return err
	}

	return outputJSON(issueToJSON(result.Issue))
}

// ---------------------------------------------------------------------------
// delete
// ---------------------------------------------------------------------------

func cmdIssueDelete(ctx context.Context, ictx issueContext, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("issue ID required")
	}

	uc := deleteissue.NewDeleteIssue(ictx.repo, ictx.logger)
	return uc.Execute(ctx, args[0])
}

// ---------------------------------------------------------------------------
// next
// ---------------------------------------------------------------------------

func cmdIssueNext(ctx context.Context, ictx issueContext, args []string) error {
	var projectID string
	for i := 0; i < len(args); i++ {
		if args[i] == "--project" && i+1 < len(args) {
			projectID = args[i+1]
			i++
		}
	}

	uc := nextprocessable.NewNextProcessable(ictx.repo)
	iss, found, err := uc.Execute(ctx, projectID)
	if err != nil {
		return err
	}
	if !found {
		return outputJSON(map[string]any{"issue": nil})
	}

	return outputJSON(issueToJSON(iss))
}

// ---------------------------------------------------------------------------
// board
// ---------------------------------------------------------------------------

func cmdIssueBoard(ctx context.Context, ictx issueContext, args []string) error {
	var projectID string
	for i := 0; i < len(args); i++ {
		if args[i] == "--project" && i+1 < len(args) {
			projectID = args[i+1]
			i++
		}
	}
	if projectID == "" {
		return fmt.Errorf("--project is required")
	}

	// Fetch all issues for the project.
	issues, err := ictx.repo.ListByProject(ctx, projectID, output.ListIssuesOptions{})
	if err != nil {
		return err
	}

	// Group by status.
	columns := []issue.Status{issue.StatusBacklog, issue.StatusTodo, issue.StatusInProgress, issue.StatusDone, issue.StatusCancelled}
	grouped := make(map[issue.Status][]issue.Issue)
	for _, iss := range issues {
		grouped[iss.Status] = append(grouped[iss.Status], iss)
	}

	// Print board.
	colWidth := 25
	// Header
	for _, s := range columns {
		items := grouped[s]
		header := fmt.Sprintf("%s (%d)", strings.ToUpper(string(s)), len(items))
		fmt.Printf("%-*s", colWidth, header)
	}
	fmt.Println()
	// Separator
	for range columns {
		fmt.Printf("%-*s", colWidth, strings.Repeat("─", colWidth-2))
	}
	fmt.Println()

	// Find max rows.
	maxRows := 0
	for _, s := range columns {
		if len(grouped[s]) > maxRows {
			maxRows = len(grouped[s])
		}
	}

	for row := 0; row < maxRows; row++ {
		for _, s := range columns {
			items := grouped[s]
			if row < len(items) {
				iss := items[row]
				shortID := iss.ID
				if len(shortID) > 6 {
					shortID = shortID[:6]
				}
				cell := fmt.Sprintf("#%s %s", shortID, truncate(iss.Title, colWidth-10))
				fmt.Printf("%-*s", colWidth, cell)
			} else {
				fmt.Printf("%-*s", colWidth, "")
			}
		}
		fmt.Println()
	}

	return nil
}

// ---------------------------------------------------------------------------
// stats
// ---------------------------------------------------------------------------

func cmdIssueStats(ctx context.Context, ictx issueContext, args []string) error {
	var projectID string
	for i := 0; i < len(args); i++ {
		if args[i] == "--project" && i+1 < len(args) {
			projectID = args[i+1]
			i++
		}
	}
	if projectID == "" {
		return fmt.Errorf("--project is required")
	}

	counts, err := ictx.repo.CountByStatus(ctx, projectID)
	if err != nil {
		return err
	}

	total := 0
	for _, c := range counts {
		total += c
	}

	// Fetch all issues for avg time and oldest.
	issues, err := ictx.repo.ListByProject(ctx, projectID, output.ListIssuesOptions{})
	if err != nil {
		return err
	}

	var avgTimeToDone string
	var oldestOpen string

	var doneCount int
	var totalDuration time.Duration
	var oldestIss *issue.Issue
	now := time.Now()

	for i := range issues {
		iss := &issues[i]
		if iss.Status == issue.StatusDone {
			doneCount++
			totalDuration += iss.UpdatedAt.Sub(iss.CreatedAt)
		}
		if !iss.Status.IsFinal() {
			if oldestIss == nil || iss.CreatedAt.Before(oldestIss.CreatedAt) {
				oldestIss = iss
			}
		}
	}

	if doneCount > 0 {
		avg := totalDuration / time.Duration(doneCount)
		avgTimeToDone = fmt.Sprintf("%.1f days", avg.Hours()/24)
	} else {
		avgTimeToDone = "n/a"
	}

	if oldestIss != nil {
		age := now.Sub(oldestIss.CreatedAt)
		shortID := oldestIss.ID
		if len(shortID) > 6 {
			shortID = shortID[:6]
		}
		oldestOpen = fmt.Sprintf("#%s (%.0f days)", shortID, age.Hours()/24)
	} else {
		oldestOpen = "n/a"
	}

	return outputJSON(map[string]any{
		"total":            total,
		"backlog":          counts[issue.StatusBacklog],
		"todo":             counts[issue.StatusTodo],
		"in_progress":      counts[issue.StatusInProgress],
		"done":             counts[issue.StatusDone],
		"cancelled":        counts[issue.StatusCancelled],
		"avg_time_to_done": avgTimeToDone,
		"oldest_open":      oldestOpen,
	})
}

// ---------------------------------------------------------------------------
// log
// ---------------------------------------------------------------------------

func cmdIssueLog(ctx context.Context, ictx issueContext, args []string) error {
	var projectID, sinceStr string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--project":
			i++
			if i < len(args) {
				projectID = args[i]
			}
		case "--since":
			i++
			if i < len(args) {
				sinceStr = args[i]
			}
		}
	}
	if projectID == "" {
		return fmt.Errorf("--project is required")
	}
	if ictx.eventStore == nil {
		return fmt.Errorf("event store not configured")
	}

	opts := output.EventQueryOptions{Limit: 50}
	if sinceStr != "" {
		since, err := parseDuration(sinceStr)
		if err != nil {
			return fmt.Errorf("invalid --since: %w", err)
		}
		t := time.Now().Add(-since)
		opts.Since = &t
	}

	events, err := ictx.eventStore.ListByProject(ctx, projectID, opts)
	if err != nil {
		return err
	}

	items := make([]map[string]any, 0, len(events))
	for _, evt := range events {
		items = append(items, map[string]any{
			"id":         evt.ID,
			"issue_id":   evt.IssueID,
			"event_type": evt.EventType,
			"payload":    evt.Payload,
			"created_at": evt.CreatedAt.Format(time.RFC3339),
		})
	}

	return outputJSON(map[string]any{"events": items})
}

// parseDuration parses shorthand durations like "2d", "1w", "3h".
func parseDuration(s string) (time.Duration, error) {
	if len(s) < 2 {
		return 0, fmt.Errorf("duration too short: %q", s)
	}
	var n int
	unit := s[len(s)-1]
	_, err := fmt.Sscanf(s[:len(s)-1], "%d", &n)
	if err != nil {
		return 0, fmt.Errorf("invalid number in duration: %q", s)
	}
	switch unit {
	case 'h':
		return time.Duration(n) * time.Hour, nil
	case 'd':
		return time.Duration(n) * 24 * time.Hour, nil
	case 'w':
		return time.Duration(n) * 7 * 24 * time.Hour, nil
	default:
		return 0, fmt.Errorf("unknown duration unit: %c (use h, d, or w)", unit)
	}
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return s[:maxLen]
	}
	return s[:maxLen-3] + "..."
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

func issueToJSON(iss issue.Issue) map[string]any {
	m := map[string]any{
		"id":         iss.ID,
		"project_id": iss.ProjectID,
		"title":      iss.Title,
		"status":     string(iss.Status),
		"priority":   iss.Priority.String(),
		"assignee":   iss.Assignee,
		"labels":     iss.Labels,
		"source":     iss.Source,
		"created_at": iss.CreatedAt.Format(time.RFC3339),
		"updated_at": iss.UpdatedAt.Format(time.RFC3339),
	}
	if iss.Description != "" {
		m["description"] = iss.Description
	}
	if iss.DueDate != nil {
		m["due_date"] = iss.DueDate.Format(time.RFC3339)
	}
	if iss.ExternalID != "" {
		m["external_id"] = iss.ExternalID
	}
	if iss.SourceURL != "" {
		m["external_url"] = iss.SourceURL
	}
	if iss.SyncedAt != nil {
		m["synced_at"] = iss.SyncedAt.Format(time.RFC3339)
	}
	return m
}
