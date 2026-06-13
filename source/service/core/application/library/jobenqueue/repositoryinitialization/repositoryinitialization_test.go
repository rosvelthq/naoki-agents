package repositoryinitialization_test

import (
	"testing"

	repoinitenqueue "naokiagents/service/core/application/library/jobenqueue/repositoryinitialization"
	repoinitpayload "naokiagents/service/core/application/usecases/vcs/capabilities/repositoryinitialization/library/payload"
)

func TestJobRequest_DecodeContract(t *testing.T) {
	raw, err := repoinitenqueue.JobRequest{
		InstallationID: "1",
		TemplateID:     "tpl-1",
		RepositoryName: "my-repo",
		Description:    "desc",
		Private:        true,
		ProjectID:      "p-1",
		UserID:         "u-1",
		Name:           "my-repo",
	}.PayloadBytes()
	if err != nil {
		t.Fatal(err)
	}
	p, err := repoinitpayload.DecodePayload(raw)
	if err != nil {
		t.Fatal(err)
	}
	if p.InstallationID != "1" || p.TemplateID != "tpl-1" || p.RepositoryName != "my-repo" {
		t.Fatalf("payload = %+v", p)
	}
	if p.Description != "desc" || !p.Private || p.ProjectID != "p-1" || p.UserID != "u-1" {
		t.Fatalf("payload = %+v", p)
	}
}
