package usecases

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"naokiagents/core/domain/issue"
	"naokiagents/core/domain/job"
	"naokiagents/core/domain/project"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

// mockProjectRegistry implements output.ProjectRegistry for testing.
type mockProjectRegistry struct {
	projects map[string]*project.Project
	trackers map[string]string // "type:dbID" -> projectName
}

func newMockProjectRegistry() *mockProjectRegistry {
	return &mockProjectRegistry{
		projects: make(map[string]*project.Project),
		trackers: make(map[string]string),
	}
}

func (r *mockProjectRegistry) Create(ctx context.Context, p *project.Project) error {
	r.projects[p.Name] = p
	for _, t := range p.IssueTrackers {
		r.trackers[t.Type+":"+t.DashboardID] = p.Name
	}
	return nil
}

func (r *mockProjectRegistry) Get(ctx context.Context, id string) (*project.Project, error) {
	return r.projects[id], nil
}

func (r *mockProjectRegistry) GetByName(ctx context.Context, name string) (*project.Project, error) {
	for _, p := range r.projects {
		if p.Name == name {
			return p, nil
		}
	}
	return nil, nil
}

func (r *mockProjectRegistry) List(ctx context.Context) ([]*project.Project, error) {
	var list []*project.Project
	for _, p := range r.projects {
		list = append(list, p)
	}
	return list, nil
}

func (r *mockProjectRegistry) Update(ctx context.Context, p *project.Project) error {
	return r.Create(ctx, p)
}

func (r *mockProjectRegistry) Delete(ctx context.Context, name string) error {
	delete(r.projects, name)
	return nil
}

func (r *mockProjectRegistry) Upsert(ctx context.Context, p *project.Project) error {
	return r.Create(ctx, p)
}

func (r *mockProjectRegistry) UpsertDirectives(_ context.Context, _ string, _ []project.Directive) error {
	return nil
}

func (r *mockProjectRegistry) ListDirectives(_ context.Context, _ string) ([]project.Directive, error) {
	return nil, nil
}

func (r *mockProjectRegistry) DeleteDirectives(_ context.Context, _ string, _ map[string]bool) error {
	return nil
}

func (r *mockProjectRegistry) FindByIssueTracker(ctx context.Context, trackerType, databaseID string) (*project.Project, error) {
	key := trackerType + ":" + databaseID
	if name, ok := r.trackers[key]; ok {
		return r.projects[name], nil
	}
	return nil, nil
}

// mockIssueTrackerMulti implements output.IssueTracker for multi-project testing.
type mockIssueTrackerMulti struct {
	issues []issue.Issue
}

func (t *mockIssueTrackerMulti) GetSchema(_ context.Context, _ string) (json.RawMessage, error) {
	return nil, nil
}

func (t *mockIssueTrackerMulti) FetchAssignedIssues(ctx context.Context, agentID string) ([]issue.Issue, error) {
	return t.issues, nil
}

func (t *mockIssueTrackerMulti) GetIssue(ctx context.Context, id string) (issue.Issue, error) {
	for _, iss := range t.issues {
		if iss.ExternalID == id {
			return iss, nil
		}
	}
	return issue.Issue{}, nil
}

func (t *mockIssueTrackerMulti) UpdateStatus(ctx context.Context, id string, status issue.Status) error {
	return nil
}

func (t *mockIssueTrackerMulti) AddComment(ctx context.Context, id, comment string) error {
	return nil
}

func (t *mockIssueTrackerMulti) GetLabels(ctx context.Context, id string) ([]string, error) {
	return nil, nil
}

func (t *mockIssueTrackerMulti) SetLabels(ctx context.Context, id string, labels []string) error {
	return nil
}

func (t *mockIssueTrackerMulti) AddLabel(ctx context.Context, id string, label string) error {
	return nil
}

func (t *mockIssueTrackerMulti) RemoveLabel(ctx context.Context, id string, label string) error {
	return nil
}

func (t *mockIssueTrackerMulti) HasChanged(ctx context.Context, id string, since time.Time) (bool, error) {
	return false, nil
}

func (t *mockIssueTrackerMulti) CheckRelevance(ctx context.Context, id string, since time.Time) (issue.ChangeRelevance, error) {
	return issue.RelevanceNone, nil
}

func (t *mockIssueTrackerMulti) GetClarificationState(ctx context.Context, id string) (issue.ClarificationState, error) {
	return issue.ClarificationNone, nil
}

func (t *mockIssueTrackerMulti) RequestClarification(ctx context.Context, id string, questions []string) error {
	return nil
}

// mockJobQueueMulti implements output.JobQueue for multi-project testing.
type mockJobQueueMulti struct {
	jobs []*job.Job
}

func (q *mockJobQueueMulti) Enqueue(ctx context.Context, j *job.Job) error {
	q.jobs = append(q.jobs, j)
	return nil
}

func (q *mockJobQueueMulti) Dequeue(ctx context.Context) (*job.Job, error) {
	if len(q.jobs) == 0 {
		return nil, nil
	}
	j := q.jobs[0]
	q.jobs = q.jobs[1:]
	return j, nil
}

func (q *mockJobQueueMulti) Update(ctx context.Context, j *job.Job) error {
	return nil
}

func (q *mockJobQueueMulti) GetByID(ctx context.Context, id string) (*job.Job, error) {
	for _, j := range q.jobs {
		if j.ID == id {
			return j, nil
		}
	}
	return nil, nil
}

func (q *mockJobQueueMulti) GetByIssueID(ctx context.Context, issueID string) (*job.Job, error) {
	for _, j := range q.jobs {
		if j.IssueID == issueID {
			return j, nil
		}
	}
	return nil, nil
}

func (q *mockJobQueueMulti) GetByIssueIDAndProject(ctx context.Context, issueID, projectID string) (*job.Job, error) {
	for _, j := range q.jobs {
		if j.IssueID == issueID && j.ProjectID == projectID {
			return j, nil
		}
	}
	return nil, nil
}

func (q *mockJobQueueMulti) ListByIssueID(ctx context.Context, issueID string) ([]*job.Job, error) {
	var result []*job.Job
	for _, j := range q.jobs {
		if j.IssueID == issueID {
			result = append(result, j)
		}
	}
	return result, nil
}

func (q *mockJobQueueMulti) ListActive(ctx context.Context) ([]*job.Job, error) {
	return q.jobs, nil
}

func (q *mockJobQueueMulti) ReclaimStale(ctx context.Context, threshold time.Duration) ([]string, error) {
	return nil, nil
}

func (q *mockJobQueueMulti) ListSubJobs(_ context.Context, _ string) ([]*job.Job, error) {
	return nil, nil
}

func (q *mockJobQueueMulti) Heartbeat(_ context.Context, _ string) error { return nil }

// mockIssueStoreMulti implements output.IssueStore for multi-project testing.
type mockIssueStoreMulti struct {
	issues map[string]*issue.Issue
}

func (s *mockIssueStoreMulti) Upsert(_ context.Context, iss *issue.Issue) error {
	if s.issues == nil {
		s.issues = make(map[string]*issue.Issue)
	}
	s.issues[iss.ID] = iss
	return nil
}

func (s *mockIssueStoreMulti) GetByID(_ context.Context, id string) (*issue.Issue, error) {
	if s.issues == nil {
		return nil, nil
	}
	return s.issues[id], nil
}

func (s *mockIssueStoreMulti) GetByExternalID(_ context.Context, _, externalID string) (*issue.Issue, error) {
	return nil, nil
}

func (s *mockIssueStoreMulti) ListByTracker(_ context.Context, _ string) ([]*issue.Issue, error) {
	return nil, nil
}

func (s *mockIssueStoreMulti) ListByStatus(_ context.Context, _ string, _ issue.Status) ([]*issue.Issue, error) {
	return nil, nil
}

func (s *mockIssueStoreMulti) Delete(_ context.Context, _ string) error {
	return nil
}

// mockLoggerMulti implements output.Logger for testing.
type mockLoggerMulti struct{}

func (l *mockLoggerMulti) Info(msg string, fields ...ports.Field)  {}
func (l *mockLoggerMulti) Warn(msg string, fields ...ports.Field)  {}
func (l *mockLoggerMulti) Error(msg string, fields ...ports.Field) {}
func (l *mockLoggerMulti) Debug(msg string, fields ...ports.Field) {}
func (l *mockLoggerMulti) WithJob(jobID string) output.Logger       { return l }
func (l *mockLoggerMulti) WithPhase(phase job.Phase) output.Logger  { return l }

func TestSyncIssuesMultiProject_CreatesJobsWithProjectID(t *testing.T) {
	ctx := context.Background()

	// Setup registry with two projects
	registry := newMockProjectRegistry()

	projectAlpha := &project.Project{
		ID:         "alpha-id",
		Name:       "alpha",
		BaseBranch: "main",
		IssueTrackers: []project.IssueTrackerRef{
			{ID: "t1", Type: "notion", DashboardID: "db-alpha"},
		},
	}
	projectBeta := &project.Project{
		ID:         "beta-id",
		Name:       "beta",
		BaseBranch: "develop",
		IssueTrackers: []project.IssueTrackerRef{
			{ID: "t2", Type: "notion", DashboardID: "db-beta"},
		},
	}

	registry.Create(ctx, projectAlpha)
	registry.Create(ctx, projectBeta)

	// Setup trackers
	trackerAlpha := &mockIssueTrackerMulti{
		issues: []issue.Issue{
			{ExternalID: "issue-1", Title: "Alpha Issue", Description: "Fix alpha bug", Assignee: "naoki", Status: issue.StatusTodo},
		},
	}
	trackerBeta := &mockIssueTrackerMulti{
		issues: []issue.Issue{
			{ExternalID: "issue-2", Title: "Beta Issue", Description: "Fix beta bug", Assignee: "naoki", Status: issue.StatusTodo},
		},
	}

	trackers := map[string]output.IssueTracker{
		"notion:db-alpha": trackerAlpha,
		"notion:db-beta":  trackerBeta,
	}
	trackerInternalIDs := map[string]string{
		"notion:db-alpha": "t1",
		"notion:db-beta":  "t2",
	}

	issueStore := &mockIssueStoreMulti{}
	jobQueue := &mockJobQueueMulti{}
	logger := &mockLoggerMulti{}

	// Execute sync
	syncUC := NewSyncIssuesMultiProject(trackers, trackerInternalIDs, registry, issueStore, jobQueue, logger)
	err := syncUC.Execute(ctx, "naoki")
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}

	// Verify jobs created with correct project IDs
	if len(jobQueue.jobs) != 2 {
		t.Fatalf("expected 2 jobs, got %d", len(jobQueue.jobs))
	}

	// Find jobs by issue ID and check project ID
	var alphaJob, betaJob *job.Job
	for _, j := range jobQueue.jobs {
		if j.IssueID == "issue-1" {
			alphaJob = j
		}
		if j.IssueID == "issue-2" {
			betaJob = j
		}
	}

	if alphaJob == nil {
		t.Fatal("alpha job not found")
	}
	if alphaJob.ProjectID != "alpha-id" {
		t.Errorf("alpha job has wrong ProjectID: got %q, want %q", alphaJob.ProjectID, "alpha-id")
	}

	if betaJob == nil {
		t.Fatal("beta job not found")
	}
	if betaJob.ProjectID != "beta-id" {
		t.Errorf("beta job has wrong ProjectID: got %q, want %q", betaJob.ProjectID, "beta-id")
	}
}

func TestParseTrackerID(t *testing.T) {
	tests := []struct {
		input    string
		wantType string
		wantDBID string
	}{
		{"notion:abc123", "notion", "abc123"},
		{"github:owner/repo", "github", "owner/repo"},
		{"linear:team-123", "linear", "team-123"},
		{"simple", "simple", ""},
	}

	for _, tc := range tests {
		gotType, gotDBID := parseTrackerID(tc.input)
		if gotType != tc.wantType || gotDBID != tc.wantDBID {
			t.Errorf("parseTrackerID(%q) = (%q, %q), want (%q, %q)",
				tc.input, gotType, gotDBID, tc.wantType, tc.wantDBID)
		}
	}
}

func TestJob_NewWithProject(t *testing.T) {
	j := job.NewWithProject("job-123", "issue-456", "my-project", 5)

	if j.ID != "job-123" {
		t.Errorf("ID = %q, want %q", j.ID, "job-123")
	}
	if j.IssueID != "issue-456" {
		t.Errorf("IssueID = %q, want %q", j.IssueID, "issue-456")
	}
	if j.ProjectID != "my-project" {
		t.Errorf("ProjectID = %q, want %q", j.ProjectID, "my-project")
	}
	if j.Priority != 5 {
		t.Errorf("Priority = %d, want %d", j.Priority, 5)
	}
	if j.Status != job.StatusPending {
		t.Errorf("Status = %v, want %v", j.Status, job.StatusPending)
	}
}
