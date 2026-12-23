package initialize

import (
	"context"
	"encoding/json"
	"testing"

	"naokiagents/service/core/application/interfaces"
	repoinitenqueue "naokiagents/service/core/application/library/jobenqueue/repositoryinitialization"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/template"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

type initProjects struct{ output.ProjectRepository }

func (initProjects) GetByID(context.Context, string) (*project.Project, error) {
	return &project.Project{ID: "prj-1", OrganizationID: "org-1"}, nil
}

type initInstallations struct {
	output.VCSInstallationRepository
}

func (initInstallations) GetByID(context.Context, string) (*vcs.Installation, error) {
	return &vcs.Installation{ID: "inst-1"}, nil
}

type initTemplates struct{ output.TemplateRepository }

func (initTemplates) GetByID(context.Context, string) (*template.Template, error) {
	return &template.Template{ID: "tmpl-1"}, nil
}

// initDispatch returns queued when set (the idempotent "already queued" case),
// otherwise a fresh job carrying the enqueued payload.
type initDispatch struct {
	queued *job.Job
	got    []repoinitenqueue.JobRequest
}

func (d *initDispatch) Enqueue(_ context.Context, reqs ...interfaces.JobEnqueueRequest) ([]job.Job, error) {
	r := reqs[0].(repoinitenqueue.JobRequest)
	d.got = append(d.got, r)
	if d.queued != nil {
		return []job.Job{*d.queued}, nil
	}
	payload, _ := r.PayloadBytes()
	return []job.Job{{ID: "job-1", Payload: payload}}, nil
}

type initSetups struct {
	output.VCSLinkSetupRepository
	created []vcs.LinkSetup
	jobs    map[string]string
	removed []string
}

func (s *initSetups) Create(_ context.Context, setup vcs.LinkSetup) (string, error) {
	s.created = append(s.created, setup)
	return "setup-new", nil
}

func (s *initSetups) SetJob(_ context.Context, id, jobID string) error {
	if s.jobs == nil {
		s.jobs = map[string]string{}
	}
	s.jobs[id] = jobID
	return nil
}

func (s *initSetups) Remove(_ context.Context, id string) error {
	s.removed = append(s.removed, id)
	return nil
}

func initUseCase(d *initDispatch, s *initSetups) *UseCase {
	return NewUseCase(initProjects{}, initInstallations{}, initTemplates{}, d, "", "").WithSetups(s)
}

func initCommand() Command {
	return Command{UserID: "usr-1", ProjectID: "prj-1", InstallationID: "inst-1", TemplateID: "tmpl-1", Name: "My App"}
}

func TestExecute_CreatesQueuedSetupTiedToItsJob(t *testing.T) {
	d, s := &initDispatch{}, &initSetups{}

	resp, err := initUseCase(d, s).Execute(context.Background(), initCommand())
	if err != nil {
		t.Fatal(err)
	}
	if len(s.created) != 1 || s.created[0].Stage != vcs.LinkSetupQueued || s.created[0].RepositoryName != "My-App" {
		t.Fatalf("setup = %+v, want one queued setup for My-App", s.created)
	}
	if d.got[0].SetupID != "setup-new" {
		t.Fatalf("job payload setup = %q, want setup-new", d.got[0].SetupID)
	}
	if s.jobs["setup-new"] != "job-1" || resp.SetupID != "setup-new" || resp.JobID != "job-1" {
		t.Fatalf("resp = %+v, jobs = %v", resp, s.jobs)
	}
}

func TestExecute_SecondClickReturnsTheSetupAlreadyQueued(t *testing.T) {
	payload, _ := json.Marshal(repoinitenqueue.JobPayload{ProjectID: "prj-1", SetupID: "setup-first"})
	d := &initDispatch{queued: &job.Job{ID: "job-first", Payload: payload}}
	s := &initSetups{}

	resp, err := initUseCase(d, s).Execute(context.Background(), initCommand())
	if err != nil {
		t.Fatal(err)
	}
	if resp.SetupID != "setup-first" || resp.JobID != "job-first" {
		t.Fatalf("resp = %+v, want the first click's setup and job", resp)
	}
	if len(s.removed) != 1 || s.removed[0] != "setup-new" {
		t.Fatalf("removed = %v, want the duplicate setup-new dropped", s.removed)
	}
}

func TestExecute_WithoutSetupsStillEnqueues(t *testing.T) {
	d := &initDispatch{}

	resp, err := NewUseCase(initProjects{}, initInstallations{}, initTemplates{}, d, "", "").Execute(context.Background(), initCommand())
	if err != nil {
		t.Fatal(err)
	}
	if resp.JobID != "job-1" || resp.SetupID != "" || d.got[0].SetupID != "" {
		t.Fatalf("resp = %+v, payload setup = %q", resp, d.got[0].SetupID)
	}
}
