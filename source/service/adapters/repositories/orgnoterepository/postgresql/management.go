package postgresql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/lib/pq"

	"naokiagents/service/core/domain/memory"
	"naokiagents/service/core/ports/output"
)

var _ output.OrgNoteManagementRepository = (*Repository)(nil)

// listLimitMax bounds one List call; callers page with the keyset.
const listLimitMax = 200

// noteColumns selects a full note from mem_org_memories aliased as n, in the
// order scanOrgNote reads them.
const noteColumns = `n.id, n.organization_id, n.project_id, n.repository_id, n.kind, n.status,
	n.audience, n.tags, n.title, n.body, n.origin, n.content_hash, n.trust, n.anchor,
	n.uses, n.helpful, n.harmful, n.last_used_at, n.created_by, n.created_by_job,
	n.approved_by, n.superseded_by, n.archived_at, n.sources, n.created_at, n.updated_at`

// viewFrom joins the names a person reads next to a note. The project join
// carries the organization, so a name never comes from another org's project.
const viewFrom = `FROM mem_org_memories n
	LEFT JOIN prj_projects p ON p.organization_id = n.organization_id AND p.id = n.project_id
	LEFT JOIN vcs_repositories vr ON vr.id = n.repository_id`

func (r *Repository) List(ctx context.Context, orgID string, f memory.OrgNoteFilter) ([]memory.OrgNoteView, error) {
	if f.Limit <= 0 || f.Limit > listLimitMax {
		f.Limit = memory.OrgNotesPageMax
	}
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT `+noteColumns+`, p.name, vr.full_name `+viewFrom+`
		 WHERE n.organization_id = $1
		   AND ($2::text = '' OR n.status = $2)
		   AND ($3::text = '' OR n.kind = $3)
		   AND ($4::uuid IS NULL OR n.project_id = $4)
		   AND ($5::uuid IS NULL OR n.repository_id = $5)
		   AND ($6::timestamptz IS NULL OR (n.created_at, n.id) < ($6, $7::uuid))
		 ORDER BY n.created_at DESC, n.id DESC
		 LIMIT $8`,
		orgID, string(f.Status), string(f.Kind), nullIfEmpty(f.ProjectID), nullIfEmpty(f.RepositoryID),
		f.Before, nullIfEmpty(f.BeforeID), f.Limit)
	if err != nil {
		return nil, fmt.Errorf("list org notes: %w", err)
	}
	defer rows.Close()
	var out []memory.OrgNoteView
	for rows.Next() {
		v, err := scanView(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (r *Repository) GetView(ctx context.Context, orgID, id string) (*memory.OrgNoteView, error) {
	row := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT `+noteColumns+`, p.name, vr.full_name `+viewFrom+`
		 WHERE n.organization_id = $1 AND n.id = $2`,
		orgID, id)
	v, err := scanView(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &v, nil
}

func (r *Repository) ListRepositoryContext(ctx context.Context, orgID string, scope memory.OrgScope) ([]memory.OrgNote, error) {
	if len(scope.RepositoryIDs) == 0 {
		return nil, nil
	}
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT `+noteColumns+`
		 FROM mem_org_memories n
		 WHERE n.organization_id = $1 AND n.status = 'ACTIVE'
		   AND n.repository_id = ANY($2::uuid[])
		   AND (n.project_id IS NULL OR n.project_id = $3::uuid)
		   AND ($4::text = '' OR cardinality(n.audience) = 0 OR $4::text = ANY(n.audience))
		   AND (n.kind = 'MAP' OR (n.kind = 'FACT' AND n.origin = 'REPO_DOC'))
		 ORDER BY n.repository_id, n.kind, n.created_at DESC, n.id DESC`,
		orgID, textArray(scope.RepositoryIDs), nullIfEmpty(scope.ProjectID), scope.Audience)
	if err != nil {
		return nil, fmt.Errorf("list repository memory: %w", err)
	}
	defer rows.Close()
	var out []memory.OrgNote
	for rows.Next() {
		var n memory.OrgNote
		if err := scanOrgNote(rows, &n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (r *Repository) CountProposed(ctx context.Context, orgID string) (int, error) {
	var n int
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT count(*) FROM mem_org_memories
		 WHERE organization_id = $1 AND kind = 'DIRECTIVE_PROPOSAL' AND status = 'PROPOSED'`,
		orgID).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count directive proposals: %w", err)
	}
	return n, nil
}

func (r *Repository) ListActiveAgent(ctx context.Context, orgID, projectID, repositoryID string) ([]memory.OrgNote, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT `+noteColumns+`
		 FROM mem_org_memories n
		 WHERE n.organization_id = $1 AND n.status = 'ACTIVE' AND n.origin = 'AGENT'
		   AND n.project_id IS NOT DISTINCT FROM $2::uuid
		   AND n.repository_id IS NOT DISTINCT FROM $3::uuid
		 ORDER BY n.uses ASC, n.created_at ASC, n.id ASC`,
		orgID, nullIfEmpty(projectID), nullIfEmpty(repositoryID))
	if err != nil {
		return nil, fmt.Errorf("list active agent notes: %w", err)
	}
	defer rows.Close()
	var out []memory.OrgNote
	for rows.Next() {
		var n memory.OrgNote
		if err := scanOrgNote(rows, &n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (r *Repository) UpdateContent(ctx context.Context, orgID, id, title, body, contentHash string) error {
	res, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE mem_org_memories
		 SET title = $3, body = $4, content_hash = $5, origin = 'HUMAN', trust = 100, updated_at = now()
		 WHERE organization_id = $1 AND id = $2
		   AND status = 'ACTIVE' AND kind IN ('LESSON', 'FACT', 'MAP')`,
		orgID, id, title, body, contentHash)
	if err != nil {
		return writeError("update org note", err)
	}
	return oneRowAffected(res)
}

func (r *Repository) UpdateAgentContent(ctx context.Context, orgID, id string, kind memory.NoteKind, title, body, contentHash string, trust int, sources []memory.NoteSource) error {
	if trust < 0 || trust > 100 {
		return fmt.Errorf("%w: trust must be 0..100", memory.ErrInvalid)
	}
	if sources == nil {
		sources = []memory.NoteSource{}
	}
	sourcesJSON, err := json.Marshal(sources)
	if err != nil {
		return fmt.Errorf("marshal sources: %w", err)
	}
	res, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE mem_org_memories
		 SET kind = $3, title = $4, body = $5, content_hash = $6, trust = $7,
		     sources = $8, updated_at = now()
		 WHERE organization_id = $1 AND id = $2
		   AND status = 'ACTIVE' AND origin = 'AGENT'`,
		orgID, id, string(kind), title, body, contentHash, trust, sourcesJSON)
	if err != nil {
		return writeError("update agent note", err)
	}
	return oneRowAffected(res)
}

func (r *Repository) SetStatus(ctx context.Context, orgID, id string, from []memory.NoteStatus, to memory.NoteStatus, approvedBy string) error {
	statuses := make([]string, len(from))
	for i, s := range from {
		statuses[i] = string(s)
	}
	res, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE mem_org_memories
		 SET status = $3,
		     archived_at = CASE WHEN $3 = 'ARCHIVED' THEN now() ELSE NULL END,
		     approved_by = COALESCE($5::uuid, approved_by),
		     updated_at = now()
		 WHERE organization_id = $1 AND id = $2 AND status = ANY($4::text[])`,
		orgID, id, string(to), textArray(statuses), nullIfEmpty(approvedBy))
	if err != nil {
		return writeError("set org note status", err)
	}
	return oneRowAffected(res)
}

func (r *Repository) Delete(ctx context.Context, orgID, id string) error {
	res, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM mem_org_memories WHERE organization_id = $1 AND id = $2`,
		orgID, id)
	if err != nil {
		return fmt.Errorf("delete org note: %w", err)
	}
	return oneRowAffected(res)
}

// writeError maps the two uniqueness rules of mem_org_memories to their
// domain errors: one active map per repository, and no duplicate content.
func writeError(op string, err error) error {
	if !isUniqueViolation(err) {
		return fmt.Errorf("%s: %w", op, err)
	}
	var pe *pq.Error
	if errors.As(err, &pe) && pe.Constraint == "mem_org_memories_repo_map_idx" {
		return memory.ErrActiveMapExists
	}
	return memory.ErrDuplicateNote
}

func oneRowAffected(res sql.Result) error {
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if n == 0 {
		return memory.ErrNoteNotFound
	}
	return nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanView(row scanner) (memory.OrgNoteView, error) {
	var (
		v                     memory.OrgNoteView
		projectName, repoName sql.NullString
	)
	if err := scanOrgNote(row, &v.Note, &projectName, &repoName); err != nil {
		return memory.OrgNoteView{}, err
	}
	v.ProjectName, v.RepositoryName = projectName.String, repoName.String
	return v, nil
}

// scanOrgNote reads noteColumns into n, then any extra columns into extra.
// sql.ErrNoRows passes through unwrapped so a getter can tell "missing".
func scanOrgNote(row scanner, n *memory.OrgNote, extra ...any) error {
	var (
		kind, status, origin                  string
		project, repo, anchor, createdBy, job sql.NullString
		approvedBy, supersededBy              sql.NullString
		audience, tags                        pq.StringArray
		lastUsed, archived                    sql.NullTime
		sources                               []byte
	)
	dest := []any{
		&n.ID, &n.OrganizationID, &project, &repo, &kind, &status,
		&audience, &tags, &n.Title, &n.Body, &origin, &n.ContentHash, &n.Trust, &anchor,
		&n.Uses, &n.Helpful, &n.Harmful, &lastUsed, &createdBy, &job,
		&approvedBy, &supersededBy, &archived, &sources, &n.CreatedAt, &n.UpdatedAt,
	}
	if err := row.Scan(append(dest, extra...)...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return err
		}
		return fmt.Errorf("scan org note: %w", err)
	}
	if err := json.Unmarshal(sources, &n.Sources); err != nil {
		return fmt.Errorf("unmarshal sources: %w", err)
	}
	n.ProjectID, n.RepositoryID, n.Anchor = project.String, repo.String, anchor.String
	n.CreatedBy, n.CreatedByJob = createdBy.String, job.String
	n.ApprovedBy, n.SupersededBy = approvedBy.String, supersededBy.String
	n.Kind, n.Status, n.Origin = memory.NoteKind(kind), memory.NoteStatus(status), memory.NoteOrigin(origin)
	n.Audience, n.Tags = audience, tags
	if lastUsed.Valid {
		n.LastUsedAt = &lastUsed.Time
	}
	if archived.Valid {
		n.ArchivedAt = &archived.Time
	}
	return nil
}
