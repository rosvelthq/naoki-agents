package postgresql

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/lib/pq"

	"naokiagents/service/core/domain/memory"
	"naokiagents/service/core/ports/output"
)

var _ output.MemoryPromotion = (*Repository)(nil)

// What makes a lesson worth promoting, and how much of a group is read. The
// policy is fixed here so a caller cannot widen what leaves an organization.
const (
	promotionMinHelpful = 2
	promotionMinOrgs    = 2
	promotionBodies     = 5
)

// PromotionCandidates reads across organizations on purpose. Source names are
// returned for the caller's leak check only.
func (r *Repository) PromotionCandidates(ctx context.Context, title string, limit int) ([]memory.PromotionCandidate, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx, `WITH notes AS (
		SELECT n.organization_id, n.repository_id, n.helpful, n.body, n.updated_at, n.id,
		       (SELECT array_agg(DISTINCT t ORDER BY t) FROM unnest(n.tags) AS t) AS tagset
		  FROM mem_org_memories n
		  JOIN org_organizations o ON o.id = n.organization_id AND o.deleted_at IS NULL
		 WHERE n.status = 'ACTIVE' AND n.kind = 'LESSON' AND n.origin = 'AGENT'
		   AND n.title = $1 AND n.helpful >= $2 AND n.harmful = 0
		   AND cardinality(n.tags) > 0
	), groups AS (
		SELECT tagset,
		       count(DISTINCT organization_id) AS orgs,
		       count(DISTINCT repository_id) AS repositories,
		       sum(helpful) AS helpful
		  FROM notes GROUP BY tagset
		HAVING count(DISTINCT organization_id) >= $3
		 ORDER BY orgs DESC, helpful DESC, tagset
		 LIMIT $4
	)
	SELECT g.tagset, g.orgs, g.repositories, g.helpful,
	       ARRAY(SELECT x.body FROM notes x WHERE x.tagset = g.tagset
	              ORDER BY x.helpful DESC, x.updated_at DESC, x.id LIMIT $5),
	       ARRAY(SELECT DISTINCT v.full_name FROM notes x
	              JOIN vcs_repositories v ON v.id = x.repository_id WHERE x.tagset = g.tagset),
	       ARRAY(SELECT DISTINCT names.name FROM notes x
	              JOIN org_organizations o ON o.id = x.organization_id,
	              LATERAL unnest(ARRAY[o.name, o.namespace]) AS names(name)
	             WHERE x.tagset = g.tagset)
	  FROM groups g
	 ORDER BY g.orgs DESC, g.helpful DESC, g.tagset`,
		title, promotionMinHelpful, promotionMinOrgs, limit, promotionBodies)
	if err != nil {
		return nil, fmt.Errorf("promotion candidates: %w", err)
	}
	defer rows.Close()
	var out []memory.PromotionCandidate
	for rows.Next() {
		var (
			c                   memory.PromotionCandidate
			tags, bodies        pq.StringArray
			repoNames, orgNames pq.StringArray
		)
		if err := rows.Scan(&tags, &c.Evidence.Orgs, &c.Evidence.Repositories, &c.Evidence.Helpful,
			&bodies, &repoNames, &orgNames); err != nil {
			return nil, fmt.Errorf("scan promotion candidate: %w", err)
		}
		c.Tags, c.Bodies = tags, bodies
		c.SourceNames = append(append([]string{}, repoNames...), orgNames...)
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *Repository) ProposalBlocked(ctx context.Context, sourceKey string, tags []string) (bool, error) {
	var blocked bool
	err := r.pg.Conn(ctx).QueryRowContext(ctx, `SELECT
		EXISTS (SELECT 1 FROM mem_plt_memories WHERE source_key = $1)
		OR EXISTS (SELECT 1 FROM mem_plt_memories
		            WHERE status = 'ACTIVE' AND tags @> $2::text[] AND tags <@ $2::text[])`,
		sourceKey, pq.StringArray(memory.NormalizeTagSet(tags))).Scan(&blocked)
	if err != nil {
		return false, fmt.Errorf("check platform proposal %s: %w", sourceKey, err)
	}
	return blocked, nil
}

func (r *Repository) InsertProposal(ctx context.Context, n memory.PlatformNote, ev memory.PromotionEvidence) (bool, error) {
	if !memory.IsProposalKey(n.SourceKey) {
		return false, fmt.Errorf("%w: proposal key %q", memory.ErrInvalid, n.SourceKey)
	}
	if err := n.Validate(); err != nil {
		return false, err
	}
	evidence, err := json.Marshal(ev)
	if err != nil {
		return false, fmt.Errorf("encode proposal evidence: %w", err)
	}
	res, err := r.pg.Conn(ctx).ExecContext(ctx, `INSERT INTO mem_plt_memories (
			source_key, kind, visibility, audience, tags, title, body, status, content_hash, evidence
		) VALUES ($1, $2, 'PRIVATE', $3, $4, $5, $6, 'PROPOSED', $7, $8)
		ON CONFLICT (source_key) DO NOTHING`,
		n.SourceKey, string(n.Kind), stringArray(n.Audience), stringArray(n.Tags),
		n.Title, n.Body, n.ComputeHash(), evidence)
	if err != nil {
		return false, fmt.Errorf("insert platform proposal %s: %w", n.SourceKey, err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("memory rows affected: %w", err)
	}
	return affected > 0, nil
}

func (r *Repository) ListProposals(ctx context.Context) ([]memory.PlatformProposal, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx, `SELECT id, source_key, kind, visibility, public_summary,
			audience, tags, title, body, content_hash, evidence, created_at, updated_at
		  FROM mem_plt_memories WHERE status = 'PROPOSED' ORDER BY created_at, source_key`)
	if err != nil {
		return nil, fmt.Errorf("list platform proposals: %w", err)
	}
	defer rows.Close()
	var out []memory.PlatformProposal
	for rows.Next() {
		var (
			p              memory.PlatformProposal
			kind, vis      string
			summary        sql.NullString
			audience, tags pq.StringArray
			evidence       []byte
		)
		n := &p.Note
		if err := rows.Scan(&n.ID, &n.SourceKey, &kind, &vis, &summary, &audience, &tags,
			&n.Title, &n.Body, &n.ContentHash, &evidence, &n.CreatedAt, &n.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan platform proposal: %w", err)
		}
		n.Kind, n.Visibility, n.Status = memory.PlatformKind(kind), memory.Visibility(vis), memory.PlatformProposed
		n.PublicSummary, n.Audience, n.Tags = summary.String, audience, tags
		if err := json.Unmarshal(evidence, &p.Evidence); err != nil {
			return nil, fmt.Errorf("decode evidence of %s: %w", n.SourceKey, err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// stringArray never yields NULL, which the NOT NULL array columns refuse.
func stringArray(s []string) pq.StringArray {
	if s == nil {
		return pq.StringArray{}
	}
	return pq.StringArray(s)
}
