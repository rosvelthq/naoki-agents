package output

import (
	"context"

	"naokiagents/service/core/domain/repoimagebuild"
)

// RepoImageBuildRepository persists per-repo image build outcomes.
//
// One row per (repository_id, fingerprint): the NAOKIFILE evaluation
// pipeline upserts here so downstream consumers ("execution",
// "code_review") can read the latest image for a repo as a single
// indexed lookup instead of scanning the queue. The pipeline also
// uses GetByFingerprint to short-circuit re-evaluations of identical
// content (cache hit before invoking the ImageBuilder).
type RepoImageBuildRepository interface {
	// Upsert inserts a Pending/Building row for (repo, fingerprint) or
	// updates the matching row's status / origin / updated_at. Returns
	// the persisted row.
	Upsert(ctx context.Context, b repoimagebuild.Build) (*repoimagebuild.Build, error)

	// MarkSucceeded transitions a row to status=succeeded with the
	// resolved digest. The id must reference an existing row.
	MarkSucceeded(ctx context.Context, id, digest string) error

	// MarkFailed transitions a row to status=failed with the error
	// message. The id must reference an existing row.
	MarkFailed(ctx context.Context, id, errMsg string) error

	// GetLatest returns the most recent row for the repository, or nil
	// if no build has been attempted.
	GetLatest(ctx context.Context, repositoryID string) (*repoimagebuild.Build, error)

	// GetByFingerprint returns the row matching (repo, fingerprint), or
	// nil. Used by the worker to dedupe re-evaluations of identical
	// content before invoking the ImageBuilder.
	GetByFingerprint(ctx context.Context, repositoryID, fingerprint string) (*repoimagebuild.Build, error)

	// UpdateSmoke writes the project-level smoke verdict for
	// (repository, fingerprint). The id must reference an existing
	// row. Smoke runs strictly after Upsert + MarkSucceeded (image
	// must be reachable), so this update never creates a row.
	UpdateSmoke(ctx context.Context, id string, s repoimagebuild.SmokeUpdate) error
}
