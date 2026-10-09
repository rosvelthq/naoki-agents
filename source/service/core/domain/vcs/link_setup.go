package vcs

import "time"

// LinkSetupStage is how far the creation of a repository from a template has
// gone. The repository-initialization job owns the stages up to the link; the
// link's NAOKIFILE evaluation and image build report the rest.
type LinkSetupStage string

const (
	LinkSetupQueued             LinkSetupStage = "queued"
	LinkSetupPreparing          LinkSetupStage = "preparing"
	LinkSetupInstalling         LinkSetupStage = "installing"
	LinkSetupCreatingRepository LinkSetupStage = "creating_repository"
	LinkSetupLinked             LinkSetupStage = "linked"
	// LinkSetupReady latches the first time the linked repository is seen
	// runnable: later pushes re-evaluate the NAOKIFILE and rebuild the image,
	// and that is the project's life, not its setup.
	LinkSetupReady LinkSetupStage = "ready"
	LinkSetupFailed             LinkSetupStage = "failed"
)

// LinkSetup is a repository being created from a template for a project: the
// pending link the app shows from the click until the link exists.
type LinkSetup struct {
	ID              string
	OrganizationID  string
	ProjectID       string
	TemplateID      string
	RepositoryName  string
	Stage           LinkSetupStage
	Error           string
	JobID           string
	LinkID          string
	CreatedByUserID string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// Terminal reports whether the job no longer moves this setup.
func (s LinkSetup) Terminal() bool {
	return s.Stage == LinkSetupLinked || s.Stage == LinkSetupReady || s.Stage == LinkSetupFailed
}
