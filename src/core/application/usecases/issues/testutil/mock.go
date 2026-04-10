package testutil

import (
	"context"
	"fmt"
	"sync"

	"naokiagents/core/domain/issue"
	"naokiagents/core/domain/job"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

// MockRepo is an in-memory InternalIssueRepository for tests.
type MockRepo struct {
	mu     sync.Mutex
	Issues map[string]issue.Issue
}

func NewMockRepo() *MockRepo {
	return &MockRepo{Issues: make(map[string]issue.Issue)}
}

func (m *MockRepo) Create(_ context.Context, iss issue.Issue) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.Issues[iss.ID]; ok {
		return fmt.Errorf("duplicate issue: %s", iss.ID)
	}
	m.Issues[iss.ID] = iss
	return nil
}

func (m *MockRepo) Get(_ context.Context, id string) (issue.Issue, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	iss, ok := m.Issues[id]
	if !ok {
		return issue.Issue{}, fmt.Errorf("issue not found: %s", id)
	}
	return iss, nil
}

func (m *MockRepo) Update(_ context.Context, iss issue.Issue) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.Issues[iss.ID]; !ok {
		return fmt.Errorf("issue not found: %s", iss.ID)
	}
	m.Issues[iss.ID] = iss
	return nil
}

func (m *MockRepo) Delete(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.Issues[id]; !ok {
		return fmt.Errorf("issue not found: %s", id)
	}
	delete(m.Issues, id)
	return nil
}

func (m *MockRepo) ListByProject(_ context.Context, projectID string, opts output.ListIssuesOptions) ([]issue.Issue, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var result []issue.Issue
	for _, iss := range m.Issues {
		if iss.ProjectID != projectID {
			continue
		}
		if opts.Filter.Status != nil && iss.Status != *opts.Filter.Status {
			continue
		}
		if opts.Filter.Priority != nil && iss.Priority != *opts.Filter.Priority {
			continue
		}
		result = append(result, iss)
	}
	if opts.Limit > 0 && len(result) > opts.Limit {
		result = result[:opts.Limit]
	}
	return result, nil
}

func (m *MockRepo) GetByExternalID(_ context.Context, projectID, source, externalID string) (issue.Issue, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, iss := range m.Issues {
		if iss.ProjectID == projectID && iss.Source == source && iss.ExternalID == externalID {
			return iss, nil
		}
	}
	return issue.Issue{}, fmt.Errorf("issue not found")
}

func (m *MockRepo) CountByStatus(_ context.Context, projectID string) (map[issue.Status]int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	counts := make(map[issue.Status]int)
	for _, iss := range m.Issues {
		if iss.ProjectID == projectID {
			counts[iss.Status]++
		}
	}
	return counts, nil
}

// MockCommentRepo is an in-memory IssueCommentRepository for tests.
type MockCommentRepo struct {
	mu       sync.Mutex
	Comments map[string]issue.Comment
}

func NewMockCommentRepo() *MockCommentRepo {
	return &MockCommentRepo{Comments: make(map[string]issue.Comment)}
}

func (m *MockCommentRepo) Create(_ context.Context, c issue.Comment) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.Comments[c.ID]; ok {
		return fmt.Errorf("duplicate comment: %s", c.ID)
	}
	m.Comments[c.ID] = c
	return nil
}

func (m *MockCommentRepo) Get(_ context.Context, id string) (issue.Comment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.Comments[id]
	if !ok {
		return issue.Comment{}, fmt.Errorf("comment not found: %s", id)
	}
	return c, nil
}

func (m *MockCommentRepo) ListByIssue(_ context.Context, issueID string, opts output.ListCommentsOptions) ([]issue.Comment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var result []issue.Comment
	for _, c := range m.Comments {
		if c.IssueID != issueID {
			continue
		}
		if opts.Filter.Kind != nil && c.Kind != *opts.Filter.Kind {
			continue
		}
		if opts.Filter.Role != nil && c.Role != *opts.Filter.Role {
			continue
		}
		result = append(result, c)
	}
	limit := opts.Limit
	if limit <= 0 {
		limit = 50
	}
	if len(result) > limit {
		result = result[:limit]
	}
	return result, nil
}

func (m *MockCommentRepo) ListReplies(_ context.Context, parentID string, opts output.ListCommentsOptions) ([]issue.Comment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var result []issue.Comment
	for _, c := range m.Comments {
		if c.ParentID != parentID {
			continue
		}
		result = append(result, c)
	}
	limit := opts.Limit
	if limit <= 0 {
		limit = 50
	}
	if len(result) > limit {
		result = result[:limit]
	}
	return result, nil
}

func (m *MockCommentRepo) GetUnansweredQuestions(_ context.Context, issueID string) ([]issue.Comment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	// Collect answers by parent.
	answered := make(map[string]bool)
	for _, c := range m.Comments {
		if c.Kind == issue.KindAnswer && c.ParentID != "" {
			answered[c.ParentID] = true
		}
	}
	var result []issue.Comment
	for _, c := range m.Comments {
		if c.IssueID == issueID && c.Kind == issue.KindQuestion && !answered[c.ID] {
			result = append(result, c)
		}
	}
	return result, nil
}

// MockLogger discards all log output.
type MockLogger struct{}

func (m *MockLogger) Debug(_ string, _ ...ports.Field)       {}
func (m *MockLogger) Info(_ string, _ ...ports.Field)        {}
func (m *MockLogger) Warn(_ string, _ ...ports.Field)        {}
func (m *MockLogger) Error(_ string, _ ...ports.Field)       {}
func (m *MockLogger) WithJob(_ string) output.Logger         { return m }
func (m *MockLogger) WithPhase(_ job.Phase) output.Logger    { return m }
