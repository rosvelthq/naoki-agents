package project

type Project struct {
	ID         string
	AccountID  string
	Name       string
	BaseBranch string

	Repositories  []Repository
	IssueTrackers []IssueTrackerRef

	Conventions Conventions
}

type Conventions struct {
	Language     string
	TestCommand  string
	LintCommand  string
	BranchPrefix string
	CommitStyle  string
}

func New(id, accountID, name, baseBranch string) *Project {
	return &Project{
		ID:            id,
		AccountID:     accountID,
		Name:          name,
		BaseBranch:    baseBranch,
		Repositories:  []Repository{},
		IssueTrackers: []IssueTrackerRef{},
	}
}

func (p *Project) AddRepository(repo Repository) {
	p.Repositories = append(p.Repositories, repo)
}

func (p *Project) AddIssueTracker(tracker IssueTrackerRef) {
	p.IssueTrackers = append(p.IssueTrackers, tracker)
}

func (p *Project) RemoveRepository(id string) bool {
	for i, r := range p.Repositories {
		if r.ID == id {
			p.Repositories = append(p.Repositories[:i], p.Repositories[i+1:]...)
			return true
		}
	}
	return false
}

func (p *Project) RemoveIssueTracker(id string) bool {
	for i, t := range p.IssueTrackers {
		if t.ID == id {
			p.IssueTrackers = append(p.IssueTrackers[:i], p.IssueTrackers[i+1:]...)
			return true
		}
	}
	return false
}

func (p *Project) PrimaryRepository() (Repository, bool) {
	if len(p.Repositories) == 0 {
		return Repository{}, false
	}
	for _, r := range p.Repositories {
		if r.Primary {
			return r, true
		}
	}
	return p.Repositories[0], true
}
