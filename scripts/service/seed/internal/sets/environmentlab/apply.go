package environmentlab

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"

	"naokiagents/scripts/service-seed/internal/sets/workbench"
	"naokiagents/scripts/service-seed/internal/wiring"
)

const (
	orgName      = "Environment Lab"
	projectName  = "Stack Demo"
	ticketName   = "Smoke test environment"
	backendRepo  = "naoki-private-repos/nsb-environment-backend"
	workerRepo   = "naoki-private-repos/nsb-environment-worker"
	frontendRepo = "naoki-private-repos/nsb-environment-frontend"

	backendRepoRID  = int64(1287638916)
	workerRepoRID   = int64(1287679280)
	frontendRepoRID = int64(1287638955)

	backendImageFingerprint  = "nsb-environment-backend-v1"
	workerImageFingerprint   = "nsb-environment-worker-v1"
	frontendImageFingerprint = "nsb-environment-frontend-v1"
)

func environmentFixture() workbench.OrgFixture {
	return workbench.OrgFixture{
		Email:        "environment@example.com",
		OrgName:      orgName,
		TrackerName:  "Environment Tracker",
		TrackerAlias: "prv",
		Projects: []workbench.Project{{
			Name: projectName,
			Repos: []workbench.Repo{
				{RepositoryRID: backendRepoRID, FullName: backendRepo},
				{RepositoryRID: workerRepoRID, FullName: workerRepo},
				{RepositoryRID: frontendRepoRID, FullName: frontendRepo},
			},
			Tickets: []workbench.Ticket{{
				Key:             "environment-smoke",
				Name:            ticketName,
				Description:     "Create an environment from the workbench Environments section. Boots backend, worker, and frontend (last link = browser entry).",
				Status:          "TO_DO",
				Priority:        1,
				AssignedAgentID: workbench.FullstackAgentID,
				Effort:          "LIGHT",
				Confidence:      90,
				Labels:          []string{"environment"},
			}},
		}},
	}
}

func applyEnvironmentLab(ctx context.Context, deps *wiring.Deps) error {
	if err := workbench.ApplyOrgFixture(ctx, deps, environmentFixture()); err != nil {
		return fmt.Errorf("org fixture: %w", err)
	}

	backendID, err := lookupRepoID(ctx, deps, backendRepo)
	if err != nil {
		return err
	}
	workerID, err := lookupRepoID(ctx, deps, workerRepo)
	if err != nil {
		return err
	}
	frontendID, err := lookupRepoID(ctx, deps, frontendRepo)
	if err != nil {
		return err
	}

	backendDigest, err := buildEnvironmentLabImage(ctx, backendImageFingerprint, environmentBackendDockerfile)
	if err != nil {
		return fmt.Errorf("build backend image: %w", err)
	}
	workerDigest, err := buildEnvironmentLabImage(ctx, workerImageFingerprint, environmentAlpineDockerfile)
	if err != nil {
		return fmt.Errorf("build worker image: %w", err)
	}
	frontendDigest, err := buildEnvironmentLabImage(ctx, frontendImageFingerprint, environmentAlpineDockerfile)
	if err != nil {
		return fmt.Errorf("build frontend image: %w", err)
	}

	if err := upsertImageBuild(ctx, deps, backendID, backendImageFingerprint, backendDigest); err != nil {
		return err
	}
	if err := upsertImageBuild(ctx, deps, workerID, workerImageFingerprint, workerDigest); err != nil {
		return err
	}
	if err := upsertImageBuild(ctx, deps, frontendID, frontendImageFingerprint, frontendDigest); err != nil {
		return err
	}

	if err := upsertNaokifile(ctx, deps, backendID, environmentBackendNaokifile); err != nil {
		return err
	}
	if err := upsertNaokifile(ctx, deps, workerID, environmentWorkerNaokifile); err != nil {
		return err
	}
	if err := upsertNaokifile(ctx, deps, frontendID, environmentFrontendNaokifile); err != nil {
		return err
	}

	_ = os.Remove("/tmp/naoki_skip_repo_blob")
	return nil
}

func upsertNaokifile(ctx context.Context, deps *wiring.Deps, repoID, content string) error {
	var organizationID, projectID string
	if err := deps.DB.QueryRowContext(ctx,
		`SELECT organization_id, project_id
		 FROM vcs_links
		 WHERE repository_id = $1
		   AND organization_id = (SELECT id FROM org_organizations WHERE name = $2)
		 LIMIT 1`,
		repoID, orgName,
	).Scan(&organizationID, &projectID); err != nil {
		return fmt.Errorf("resolve naokifile scope for %s: %w", repoID, err)
	}

	var revisionID string
	if err := deps.DB.QueryRowContext(ctx,
		`WITH inserted AS (
		    INSERT INTO wsp_naokifile_revisions (
		        organization_id, project_id, repository_id, source_kind, authored_content, normalized_content,
		        document_hash, image_fingerprint, base_branch, base_commit_sha, author_kind, idempotency_key, proposal_state
		    ) VALUES (
		        $1, $2, $3, 'DRAFT', $4, $4, 'environment-lab-seed', 'environment-lab-seed',
		        'main', 'environment-lab-seed', 'SYSTEM', md5('environment-lab:' || $3)::uuid, 'NONE'
		    )
		    ON CONFLICT (organization_id, project_id, repository_id, idempotency_key) DO NOTHING
		    RETURNING id
		 )
		 SELECT id FROM inserted
		 UNION ALL
		 SELECT id FROM wsp_naokifile_revisions
		 WHERE organization_id = $1
		   AND project_id = $2
		   AND repository_id = $3
		   AND idempotency_key = md5('environment-lab:' || $3)::uuid
		 LIMIT 1`,
		organizationID, projectID, repoID, []byte(content),
	).Scan(&revisionID); err != nil {
		return fmt.Errorf("upsert naokifile revision for %s: %w", repoID, err)
	}
	if _, err := deps.DB.ExecContext(ctx,
		`INSERT INTO wsp_naokifiles (
		    organization_id, project_id, repository_id, head_revision_id, source_kind, version, updated_at, superseded_at
		 ) VALUES ($1, $2, $3, $4, 'DRAFT', 1, now(), NULL)
		 ON CONFLICT (organization_id, project_id, repository_id) DO UPDATE SET
		    head_revision_id = EXCLUDED.head_revision_id,
		    source_kind = EXCLUDED.source_kind,
		    version = wsp_naokifiles.version + 1,
		    updated_at = now(),
		    superseded_at = NULL`,
		organizationID, projectID, repoID, revisionID,
	); err != nil {
		return fmt.Errorf("upsert naokifile head for %s: %w", repoID, err)
	}
	return nil
}

func upsertImageBuild(ctx context.Context, deps *wiring.Deps, repoID, fingerprint, digest string) error {
	if _, err := deps.DB.ExecContext(ctx,
		`INSERT INTO wsp_image_builds
		    (repository_id, fingerprint, digest, origin, status, created_at, updated_at)
		 VALUES ($1, $2, $3, 'repo_blob', 'succeeded', now(), now())
		 ON CONFLICT (repository_id, fingerprint) DO UPDATE SET
		    digest = EXCLUDED.digest,
		    origin = 'repo_blob',
		    status = 'succeeded',
		    error = NULL,
		    updated_at = now()`,
		repoID, fingerprint, digest,
	); err != nil {
		return fmt.Errorf("upsert image build for %s: %w", fingerprint, err)
	}
	return nil
}

func lookupRepoID(ctx context.Context, deps *wiring.Deps, fullName string) (string, error) {
	var id string
	err := deps.DB.QueryRowContext(ctx,
		`SELECT id FROM vcs_repositories WHERE full_name = $1 LIMIT 1`, fullName,
	).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("repository %q not found", fullName)
	}
	if err != nil {
		return "", err
	}
	return id, nil
}
