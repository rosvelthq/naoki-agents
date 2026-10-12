package retry

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"naokiagents/service/core/application/interfaces"
	repoinitenqueue "naokiagents/service/core/application/library/jobenqueue/repositoryinitialization"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

type fakeProjects struct{ output.ProjectRepository }

func (fakeProjects) GetByID(_ context.Context, id string) (*project.Project, error) {
	if id != "prj-1" {
		return nil, nil
	}
	return &project.Project{ID: "prj-1", OrganizationID: "org-1"}, nil
}

type fakeSetups struct {
	output.VCSLinkSetupRepository
	row    *vcs.LinkSetup
	stages []vcs.LinkSetupStage
	jobID  string
}

func (s *fakeSetups) GetByID(context.Context, string) (*vcs.LinkSetup, error) { return s.row, nil }

func (s *fakeSetups) Advance(_ context.Context, _ string, stage vcs.LinkSetupStage, _, _ string) error {
	s.stages = append(s.stages, stage)
	return nil
}

func (s *fakeSetups) SetJob(_ context.Context, _, jobID string) error {
	s.jobID = jobID
	return nil
}

type fakeJobs struct {
	output.JobQueue
	j *job.Job
}

func (q fakeJobs) GetByID(context.Context, string) (*job.Job, error) { return q.j, nil }

type fakeDispatch struct {
	got []repoinitenqueue.JobRequest
	err error
}

func (d *fakeDispatch) Enqueue(_ context.Context, reqs ...interfaces.JobEnqueueRequest) ([]job.Job, error) {
	if d.err != nil {
		return nil, d.err
	}
	for _, r := range reqs {
		d.got = append(d.got, r.(repoinitenqueue.JobRequest))
	}
	return []job.Job{{ID: "job-2"}}, nil
}

func failedJob(t *testing.T) *job.Job {
	t.Helper()
	payload, err := json.Marshal(repoinitenqueue.JobPayload{
		InstallationID: "inst-1", TemplateID: "tpl-1", RepositoryName: "org-1__qa",
		Description: "d", Private: true, ProjectID: "prj-1", UserID: "usr-1", SetupID: "set-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	return &job.Job{ID: "job-1", Status: job.StatusFinished, Payload: payload}
}

func failedSetup() *vcs.LinkSetup {
	return &vcs.LinkSetup{ID: "set-1", ProjectID: "prj-1", JobID: "job-1", Stage: vcs.LinkSetupFailed}
}

// A failed setup is queued again with the original request -- visibility
// included, which the setup row does not keep -- on the same setup row.
func TestRetryRequeuesTheOriginalRequest(t *testing.T) {
	setups := &fakeSetups{row: failedSetup()}
	dispatch := &fakeDispatch{}
	uc := NewUseCase(fakeProjects{}, setups, fakeJobs{j: failedJob(t)}, dispatch)

	resp, err := uc.Execute(context.Background(), Command{ProjectID: "prj-1", SetupID: "set-1"})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if resp.SetupID != "set-1" || resp.JobID != "job-2" {
		t.Fatalf("resp = %+v", resp)
	}
	if len(dispatch.got) != 1 {
		t.Fatalf("enqueued %d jobs, want 1", len(dispatch.got))
	}
	r := dispatch.got[0]
	if !r.Private || r.InstallationID != "inst-1" || r.TemplateID != "tpl-1" || r.RepositoryName != "org-1__qa" || r.SetupID != "set-1" || r.OrgID != "org-1" {
		t.Errorf("request = %+v, want the original one on the same setup", r)
	}
	if len(setups.stages) != 1 || setups.stages[0] != vcs.LinkSetupQueued {
		t.Errorf("stages = %v, want [queued]", setups.stages)
	}
	if setups.jobID != "job-2" {
		t.Errorf("setup job = %q, want job-2", setups.jobID)
	}
}

func TestRetryRefusesWhatIsNotFailed(t *testing.T) {
	running := failedJob(t)
	running.Status = job.StatusRunning
	linked := failedSetup()
	linked.LinkID = "lnk-1"
	other := failedSetup()
	other.ProjectID = "prj-2"

	cases := []struct {
		name  string
		setup *vcs.LinkSetup
		job   *job.Job
		want  error
	}{
		{"still running", failedSetup(), running, ErrNotRetryable},
		{"already linked", linked, failedJob(t), ErrNotRetryable},
		{"job gone", failedSetup(), nil, ErrNotRetryable},
		{"other project", other, failedJob(t), ErrSetupNotFound},
		{"unknown setup", nil, failedJob(t), ErrSetupNotFound},
	}
	for _, tc := range cases {
		dispatch := &fakeDispatch{}
		uc := NewUseCase(fakeProjects{}, &fakeSetups{row: tc.setup}, fakeJobs{j: tc.job}, dispatch)
		_, err := uc.Execute(context.Background(), Command{ProjectID: "prj-1", SetupID: "set-1"})
		if !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", tc.name, err, tc.want)
		}
		if len(dispatch.got) != 0 {
			t.Errorf("%s: enqueued a job", tc.name)
		}
	}
}

// When the queue refuses, the setup goes back to failed instead of sitting in
// queued with no job behind it.
func TestRetryEnqueueFailureLeavesTheSetupFailed(t *testing.T) {
	setups := &fakeSetups{row: failedSetup()}
	uc := NewUseCase(fakeProjects{}, setups, fakeJobs{j: failedJob(t)}, &fakeDispatch{err: errors.New("down")})
	if _, err := uc.Execute(context.Background(), Command{ProjectID: "prj-1", SetupID: "set-1"}); err == nil {
		t.Fatal("want an error")
	}
	if n := len(setups.stages); n != 2 || setups.stages[n-1] != vcs.LinkSetupFailed {
		t.Errorf("stages = %v, want [queued failed]", setups.stages)
	}
}
