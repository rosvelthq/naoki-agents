package list

import (
	"time"

	"naokiagents/service/core/application/interfaces"
)

// Stage is where a repository created from a template stands, end to end: the
// job's own stages, then the link's NAOKIFILE evaluation and image build.
type Stage string

const (
	StageQueued             Stage = "queued"
	StagePreparing          Stage = "preparing"
	StageInstalling         Stage = "installing"
	StageCreatingRepository Stage = "creating_repository"
	StageEvaluating         Stage = "evaluating"
	StageBuildingImage      Stage = "building_image"
	StageVerifyingImage     Stage = "verifying_image"
	StageReady              Stage = "ready"
	StageFailed             Stage = "failed"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	Setups []Setup
}

type Setup struct {
	ID             string
	TemplateID     string
	RepositoryName string
	RepoFullName   string
	LinkID         string
	Stage          Stage
	Error          string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}
