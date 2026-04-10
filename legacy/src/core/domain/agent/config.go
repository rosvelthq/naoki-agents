package agent

import "time"

type ModelTier string

const (
	TierLight  ModelTier = "light"
	TierMedium ModelTier = "medium"
	TierHeavy  ModelTier = "heavy"
)

type Config struct {
	TokenBudgetPerJob int64
	MaxJobRetries     int
	Concurrency       int
	PollingInterval   time.Duration

	Models map[ModelTier]string // tier → concrete model name
}

// WorkspaceConfig describes a project the agent works on.
type WorkspaceConfig struct {
	WorkspaceID   string
	LocalPath     string
	Remote        string
	DefaultBranch string
	Tracker       TrackerRef
	Conventions   Conventions
}

type TrackerRef struct {
	Type       string // "notion"
	DatabaseID string
}

type Conventions struct {
	Language     string
	TestCommand  string
	LintCommand  string
	BranchPrefix string
	CommitStyle  string
}
