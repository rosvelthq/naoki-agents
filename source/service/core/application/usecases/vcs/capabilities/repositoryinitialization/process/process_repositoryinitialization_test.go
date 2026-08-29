package process_test

import (
	"context"
	"encoding/json"
	"testing"

	"naokiagents/service/core/application/usecases/vcs/capabilities/repositoryinitialization/library/payload"
	"naokiagents/service/core/application/usecases/vcs/capabilities/repositoryinitialization/process"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/template"
)

type fakeTemplates struct {
	tmpl *template.Template
	err  error
}

func (f *fakeTemplates) Create(context.Context, template.Template) (string, error) {
	panic("unused")
}

func (f *fakeTemplates) GetByID(_ context.Context, _ string) (*template.Template, error) {
	return f.tmpl, f.err
}

func (f *fakeTemplates) GetLatestByPackageID(context.Context, string) (*template.Template, error) {
	panic("unused")
}

func (f *fakeTemplates) GetByPackageIDAndVersion(context.Context, string, int) (*template.Template, error) {
	panic("unused")
}

func (f *fakeTemplates) ListLatest(context.Context, template.Stacks, int, int) ([]template.Template, int, error) {
	panic("unused")
}

func (f *fakeTemplates) ListVersions(context.Context, string) ([]template.Template, error) {
	panic("unused")
}

func (f *fakeTemplates) Deprecate(context.Context, string) error {
	panic("unused")
}

func TestExecute_badPayload(t *testing.T) {
	uc := process.NewUseCase(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)

	resp, err := uc.Execute(context.Background(), process.Command{
		JobID:   "job-1",
		Payload: []byte("not-json"),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Status != job.LogStatusUnworkable {
		t.Fatalf("Status = %q, want %q", resp.Status, job.LogStatusUnworkable)
	}
}

func TestExecute_templateNotFound(t *testing.T) {
	raw, err := json.Marshal(payload.Payload{
		InstallationID: "inst-1",
		TemplateID:     "missing",
		RepositoryName: "my-repo",
		ProjectID:      "prj-1",
		UserID:         "usr-1",
	})
	if err != nil {
		t.Fatal(err)
	}

	uc := process.NewUseCase(
		&fakeTemplates{tmpl: nil},
		nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
		nil, nil, nil, nil, nil,
	)

	resp, err := uc.Execute(context.Background(), process.Command{JobID: "job-1", Payload: raw})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Status != job.LogStatusUnworkable {
		t.Fatalf("Status = %q, want %q", resp.Status, job.LogStatusUnworkable)
	}
	if resp.Note != "template not found: missing" {
		t.Fatalf("Note = %q", resp.Note)
	}
}
