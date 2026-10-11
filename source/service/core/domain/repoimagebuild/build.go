// Package repoimagebuild describes the persistent record of one
// OCI image build attempt for a linked repository.
//
// One row per (repository, fingerprint): the NAOKIFILE evaluation
// pipeline upserts here so downstream jobs can look up "the current
// image for repo X" without scanning the queue. Origin records where
// the resolved NAOKIFILE bytes came from (committed blob vs. database
// draft), and Status carries the lifecycle of the build itself.
package repoimagebuild

import (
	"errors"
	"time"

	"naokiagents/service/core/domain/naokifile"
)

// Status is the lifecycle of a single build attempt.
type Status string

const (
	StatusPending   Status = "pending"
	StatusBuilding  Status = "building"
	StatusSucceeded Status = "succeeded"
	StatusFailed    Status = "failed"
)

var validStatuses = map[Status]bool{
	StatusPending:   true,
	StatusBuilding:  true,
	StatusSucceeded: true,
	StatusFailed:    true,
}

// IsValid reports whether s is a recognised status.
func (s Status) IsValid() bool { return validStatuses[s] }

func (s Status) String() string { return string(s) }

// Build is the persistent record of one image build attempt.
//
// Digest is empty on non-Succeeded rows; Error is non-empty only on
// Failed rows. CreatedAt / UpdatedAt are managed by the adapter.
//
// Smoke* fields capture the project-level smoke phase (step 16): a
// post-publish run of WORKFLOWS.SCRIPTS.SETUP plus one configured
// smoke entry against the cloned repo. SmokeStatus is empty on rows
// from before smoke landed; the worker treats empty as "not yet
// smoked" (eligible to smoke).
type Build struct {
	ID           string
	RepositoryID string
	Fingerprint  string
	Digest       string
	Origin       naokifile.Origin
	Status       Status
	Error        string
	CreatedAt    time.Time
	UpdatedAt    time.Time

	SmokeStatus     SmokeStatus
	SmokeFailedIn   string // "SETUP" | "<smoke entry>" | "" — which workflow failed
	SmokeExitCode   int    // valid only when SmokeStatus is set
	SmokeLogTail    string // last ~16KiB of combined output
	SmokeDurationMs int    // wall-clock duration of the smoke run
	SmokedAt        *time.Time
	// SmokeSkipReason is set when SmokeStatus==Skipped. See [SmokeUpdate.SkipReason].
	SmokeSkipReason string
}

// SmokeStatus is the lifecycle of one (repository, fingerprint) smoke
// attempt. Empty string means "not yet smoked" — the worker considers
// that eligible to attempt.
type SmokeStatus string

const (
	SmokeStatusPending SmokeStatus = "pending"
	SmokeStatusPassed  SmokeStatus = "passed"
	SmokeStatusFailed  SmokeStatus = "failed"
	// SmokeStatusSkipped covers the degenerate case where the
	// NAOKIFILE has no SETUP and no configured smoke entry — there is
	// nothing for the smoker to run, so we record the verdict
	// without invoking the runtime.
	SmokeStatusSkipped SmokeStatus = "skipped"
)

var validSmokeStatuses = map[SmokeStatus]bool{
	SmokeStatusPending: true,
	SmokeStatusPassed:  true,
	SmokeStatusFailed:  true,
	SmokeStatusSkipped: true,
}

// IsValid reports whether s is a recognised smoke status. The empty
// string ("not yet smoked") is intentionally **not** valid — the
// adapter treats absence as NULL on write.
func (s SmokeStatus) IsValid() bool { return validSmokeStatuses[s] }

func (s SmokeStatus) String() string { return string(s) }

// SmokeSatisfiesReadiness reports whether a smoke outcome is acceptable for
// ticket/image readiness (D-NFL-06). Passed always qualifies. Skipped qualifies
// only when it means NOT_CONFIGURED (no CHECK / no scripts) — never when smoke
// was skipped for awaiting_configuration.
func SmokeSatisfiesReadiness(status SmokeStatus, skipReason string) bool {
	switch status {
	case SmokeStatusPassed:
		return true
	case SmokeStatusSkipped:
		return skipReason != SkipReasonAwaitingConfiguration
	default:
		return false
	}
}

// SmokeUpdate is the payload for [output.RepoImageBuildRepository.UpdateSmoke].
// It is a denormalized projection of the smoke columns so the adapter
// can do a single UPDATE without re-validating the parent row.
type SmokeUpdate struct {
	Status     SmokeStatus
	FailedIn   string
	ExitCode   int
	LogTail    string
	DurationMs int
	SmokedAt   time.Time
	// SkipReason annotates Status==Skipped with *why*. Recognised values
	// match repo_image_builds.smoke_skip_reason CHECK:
	//   awaiting_configuration — env/secret declarations unresolved at smoke time
	//   no_workflow_scripts — no SETUP and no smoke entry (default CHECK) steps
	// Empty means no reason recorded — the adapter writes NULL.
	SkipReason string
}

// Skip-reason values persisted on repo_image_builds.smoke_skip_reason.
const (
	SkipReasonAwaitingConfiguration = "awaiting_configuration"
	SkipReasonNoWorkflowScripts     = "no_workflow_scripts"
)

// New validates required fields and returns a Build ready to be handed
// to the repository's Upsert. Status defaults to Pending when empty.
func New(repositoryID, fingerprint string, origin naokifile.Origin, status Status) (*Build, error) {
	if repositoryID == "" {
		return nil, errors.New("repository_id is required")
	}
	if fingerprint == "" {
		return nil, errors.New("fingerprint is required")
	}
	switch origin {
	case naokifile.OriginRepoBlob, naokifile.OriginDatabase:
	default:
		return nil, errors.New("invalid origin")
	}
	if status == "" {
		status = StatusPending
	}
	if !status.IsValid() {
		return nil, errors.New("invalid status")
	}
	return &Build{
		RepositoryID: repositoryID,
		Fingerprint:  fingerprint,
		Origin:       origin,
		Status:       status,
	}, nil
}
