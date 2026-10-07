package postgresql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/lib/pq"

	"naokiagents/service/core/domain/memory"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.OrgNoteRepository = (*Repository)(nil)

type Repository struct {
	pg *postgresql.Client
}

func NewRepository(pg *postgresql.Client) *Repository {
	return &Repository{pg: pg}
}

// scopeWhere is shared by the index and the search: the notes of one org that
// apply to a project/repository. $1 is always the organization. A NULL scope
// parameter only matches org-wide rows (x = NULL is never true).
const scopeWhere = `organization_id = $1 AND status = 'ACTIVE'
	AND (repository_id IS NULL OR repository_id = $2::uuid)
	AND (project_id IS NULL OR project_id = $3::uuid)
	AND ($4::text = '' OR cardinality(audience) = 0 OR $4::text = ANY(audience))`

// multiScopeWhere is scopeWhere for a set of repositories ($2 is a uuid[]),
// used when the scope is a project with several linked repositories.
const multiScopeWhere = `organization_id = $1 AND status = 'ACTIVE'
	AND (repository_id IS NULL OR repository_id = ANY($2::uuid[]))
	AND (project_id IS NULL OR project_id = $3::uuid)
	AND ($4::text = '' OR cardinality(audience) = 0 OR $4::text = ANY(audience))`

// scopeFilter picks the WHERE clause for scope and the value bound as $2.
func scopeFilter(scope memory.OrgScope) (where string, repositories any) {
	if scope.RepositoryIDs != nil {
		return multiScopeWhere, textArray(scope.RepositoryIDs)
	}
	return scopeWhere, nullIfEmpty(scope.RepositoryID)
}

func (r *Repository) Create(ctx context.Context, orgID string, n memory.OrgNote) (string, error) {
	if orgID == "" || n.OrganizationID != orgID {
		return "", fmt.Errorf("%w: note organization does not match", memory.ErrInvalid)
	}
	if err := n.Validate(); err != nil {
		return "", err
	}
	sources := n.Sources
	if sources == nil {
		sources = []memory.NoteSource{}
	}
	sourcesJSON, err := json.Marshal(sources)
	if err != nil {
		return "", fmt.Errorf("marshal sources: %w", err)
	}
	trust := n.Trust
	if trust == 0 {
		trust = memory.DefaultTrust(n.Origin)
	}
	var id string
	err = r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO mem_org_memories (
			organization_id, project_id, repository_id, kind, status, audience, tags,
			title, body, origin, content_hash, anchor, created_by, created_by_job,
			approved_by, sources, trust
		 ) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)
		 RETURNING id`,
		orgID, nullIfEmpty(n.ProjectID), nullIfEmpty(n.RepositoryID), string(n.Kind), string(n.Status),
		textArray(n.Audience), textArray(n.Tags), n.Title, n.Body, string(n.Origin), n.ContentHash,
		nullIfEmpty(n.Anchor), nullIfEmpty(n.CreatedBy), nullIfEmpty(n.CreatedByJob),
		nullIfEmpty(n.ApprovedBy), sourcesJSON, trust,
	).Scan(&id)
	if err != nil {
		if isUniqueViolation(err) {
			var pe *pq.Error
			if errors.As(err, &pe) && pe.Constraint == "mem_org_memories_repo_map_idx" {
				return "", memory.ErrActiveMapExists
			}
			return "", memory.ErrDuplicateNote
		}
		return "", fmt.Errorf("insert org note: %w", err)
	}
	return id, nil
}

func (r *Repository) Get(ctx context.Context, orgID, id string) (*memory.OrgNote, error) {
	var (
		n                                     memory.OrgNote
		kind, status, origin                  string
		project, repo, anchor, createdBy, job sql.NullString
		approvedBy, supersededBy              sql.NullString
		audience, tags                        pq.StringArray
		lastUsed, archived                    sql.NullTime
		sources                               []byte
	)
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT id, organization_id, project_id, repository_id, kind, status, audience, tags,
			title, body, origin, content_hash, trust, anchor, uses, helpful, harmful, last_used_at,
			created_by, created_by_job, approved_by, superseded_by, archived_at, sources,
			created_at, updated_at
		 FROM mem_org_memories WHERE organization_id = $1 AND id = $2`,
		orgID, id,
	).Scan(&n.ID, &n.OrganizationID, &project, &repo, &kind, &status, &audience, &tags,
		&n.Title, &n.Body, &origin, &n.ContentHash, &n.Trust, &anchor, &n.Uses, &n.Helpful, &n.Harmful, &lastUsed,
		&createdBy, &job, &approvedBy, &supersededBy, &archived, &sources,
		&n.CreatedAt, &n.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get org note: %w", err)
	}
	if err := json.Unmarshal(sources, &n.Sources); err != nil {
		return nil, fmt.Errorf("unmarshal sources: %w", err)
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
	return &n, nil
}

func (r *Repository) ListIndex(ctx context.Context, orgID string, scope memory.OrgScope) ([]memory.NoteRef, error) {
	where, repositories := scopeFilter(scope)
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT id, kind, title, tags, repository_id FROM mem_org_memories WHERE `+where+`
		 ORDER BY created_at DESC, id DESC`,
		orgID, repositories, nullIfEmpty(scope.ProjectID), scope.Audience)
	if err != nil {
		return nil, fmt.Errorf("list org notes: %w", err)
	}
	return scanRefs(rows)
}

func (r *Repository) Search(ctx context.Context, orgID string, scope memory.OrgScope, text string, tags []string, limit int) ([]memory.NoteRef, error) {
	if limit <= 0 {
		limit = 10
	}
	where, repositories := scopeFilter(scope)
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT id, kind, title, tags, repository_id FROM mem_org_memories WHERE `+where+`
		   AND search @@ websearch_to_tsquery('simple', $5)
		   AND (cardinality($6::text[]) = 0 OR tags && $6::text[])
		 ORDER BY ts_rank(search, websearch_to_tsquery('simple', $5)) DESC, id DESC
		 LIMIT $7`,
		orgID, repositories, nullIfEmpty(scope.ProjectID), scope.Audience,
		text, textArray(tags), limit)
	if err != nil {
		return nil, fmt.Errorf("search org notes: %w", err)
	}
	return scanRefs(rows)
}

func scanRefs(rows *sql.Rows) ([]memory.NoteRef, error) {
	defer rows.Close()
	var out []memory.NoteRef
	for rows.Next() {
		var ref memory.NoteRef
		var tags pq.StringArray
		var repo sql.NullString
		if err := rows.Scan(&ref.ID, &ref.Kind, &ref.Title, &tags, &repo); err != nil {
			return nil, fmt.Errorf("scan org note: %w", err)
		}
		ref.Tags, ref.RepositoryID = tags, repo.String
		out = append(out, ref)
	}
	return out, rows.Err()
}

func (r *Repository) Archive(ctx context.Context, orgID, id string) error {
	res, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE mem_org_memories
		 SET status = 'ARCHIVED', archived_at = now(), updated_at = now()
		 WHERE organization_id = $1 AND id = $2 AND status <> 'ARCHIVED'`,
		orgID, id)
	if err != nil {
		return fmt.Errorf("archive org note: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if n == 0 {
		return memory.ErrNoteNotFound
	}
	return nil
}

func (r *Repository) Supersede(ctx context.Context, orgID, oldID, newID string) error {
	res, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE mem_org_memories
		 SET status = 'ARCHIVED', archived_at = now(), superseded_by = $3, updated_at = now()
		 WHERE organization_id = $1 AND id = $2 AND superseded_by IS NULL
		   AND EXISTS (SELECT 1 FROM mem_org_memories n WHERE n.organization_id = $1 AND n.id = $3)`,
		orgID, oldID, newID)
	if err != nil {
		return fmt.Errorf("supersede org note: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if n == 0 {
		return memory.ErrNoteNotFound
	}
	return nil
}

func (r *Repository) ApplyCounters(ctx context.Context, orgID string, deltas []memory.CounterDelta) error {
	if len(deltas) == 0 {
		return nil
	}
	ids := make([]string, len(deltas))
	uses := make([]int64, len(deltas))
	helpful := make([]int64, len(deltas))
	harmful := make([]int64, len(deltas))
	usedAt := make([]string, len(deltas))
	for i, d := range deltas {
		ids[i], uses[i], helpful[i], harmful[i] = d.NoteID, int64(d.Uses), int64(d.Helpful), int64(d.Harmful)
		usedAt[i] = d.UsedAt.UTC().Format(time.RFC3339Nano)
	}
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE mem_org_memories n SET
			uses = n.uses + d.uses, helpful = n.helpful + d.helpful, harmful = n.harmful + d.harmful,
			last_used_at = GREATEST(COALESCE(n.last_used_at, d.used_at), d.used_at),
			updated_at = now()
		 FROM unnest($2::uuid[], $3::int[], $4::int[], $5::int[], $6::timestamptz[])
			AS d(id, uses, helpful, harmful, used_at)
		 WHERE n.id = d.id AND n.organization_id = $1`,
		orgID, pq.StringArray(ids), pq.Int64Array(uses), pq.Int64Array(helpful), pq.Int64Array(harmful), pq.StringArray(usedAt))
	if err != nil {
		return fmt.Errorf("apply org note counters: %w", err)
	}
	return nil
}

func isUniqueViolation(err error) bool {
	var pe *pq.Error
	if errors.As(err, &pe) {
		return pe.Code == "23505"
	}
	return postgresql.IsUniqueViolation(err)
}
