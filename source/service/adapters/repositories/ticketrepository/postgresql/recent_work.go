package postgresql

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/lib/pq"

	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.WorkStatusRepository = (*WorkStatusRepository)(nil)

// WorkStatusRepository reads recent work from tickets, their members and
// their threads in one query, scoped to the current organization.
type WorkStatusRepository struct {
	pg  *postgresql.Client
	org input.CurrentOrganization
}

func NewWorkStatusRepository(pg *postgresql.Client, org input.CurrentOrganization) *WorkStatusRepository {
	if org == nil {
		panic("ticketrepository: current organization is required")
	}
	return &WorkStatusRepository{pg: pg, org: org}
}

const (
	defaultRecentWorkLimit = 30
	maxRecentWorkLimit     = 100
)

// recentWorkQuery: every table is filtered by the organization ($1). The last
// activity of a ticket is the newest of its own update and the newest
// published row of each of its threads (read from the (thread, position)
// index). A session waits for its user when the newest of its turn
// boundaries — a user row, a human answer to an ask, a turn_ended — is a
// turn_ended that stopped on AWAITING_USER.
const recentWorkQuery = `
WITH base AS (
	SELECT t.id, t.name, t.kind, t.status, t.substatus, COALESCE(t.agentic, '') AS agentic,
	       tr.project_id, p.name AS project_name,
	       COALESCE(t.creator_account_id::text, '') AS creator,
	       t.updated_at, ss.chat_thread_id
	FROM tkt_tickets t
	JOIN tkt_trackers tr ON tr.organization_id = t.organization_id AND tr.id = t.ticket_tracker_id
	JOIN prj_projects p ON p.organization_id = tr.organization_id AND p.id = tr.project_id
	LEFT JOIN tkt_session_state ss ON ss.organization_id = t.organization_id AND ss.ticket_id = t.id
	WHERE t.organization_id = $1
	  AND ($3::text = '' OR tr.project_id = NULLIF($3::text, '')::uuid)
),
activity AS (
	SELECT b.*, GREATEST(b.updated_at, COALESCE(last.at, b.updated_at)) AS last_activity
	FROM base b
	LEFT JOIN LATERAL (
		SELECT max(newest.published_at) AS at
		FROM thr_ticket_threads l
		CROSS JOIN LATERAL (
			SELECT m.published_at FROM thr_messages m
			WHERE m.organization_id = l.organization_id AND m.thread_id = l.thread_id AND m.position IS NOT NULL
			ORDER BY m.position DESC LIMIT 1
		) newest
		WHERE l.organization_id = $1 AND l.ticket_id = b.id
	) last ON true
)
SELECT a.id::text, a.name, a.kind, a.status, a.substatus, a.agentic,
       a.project_id::text, a.project_name, a.creator,
       COALESCE((SELECT array_agg(tm.account_id::text ORDER BY tm.created_at)
                 FROM tkt_ticket_members tm
                 WHERE tm.organization_id = $1 AND tm.ticket_id = a.id), '{}'::text[]),
       COALESCE(a.chat_thread_id::text, ''), a.last_activity,
       COALESCE((SELECT x.type = 'event' AND x.payload->'view'->>'stopReason' = 'AWAITING_USER'
                 FROM thr_messages x
                 WHERE x.organization_id = $1 AND x.thread_id = a.chat_thread_id AND x.position IS NOT NULL
                   AND (x.type = 'user'
                        OR (x.type = 'tool_result' AND x.account_id IS NOT NULL)
                        OR (x.type = 'event' AND x.payload->'view'->>'kind' = 'turn_ended'))
                 ORDER BY x.position DESC LIMIT 1), false)
FROM activity a
WHERE a.last_activity >= $2
  AND ($4::text = ''
       OR a.creator = $4::text
       OR EXISTS (SELECT 1 FROM tkt_ticket_members tm
                  WHERE tm.organization_id = $1 AND tm.ticket_id = a.id AND tm.account_id = NULLIF($4::text, '')::uuid)
       OR EXISTS (SELECT 1 FROM thr_ticket_threads l
                  JOIN thr_messages m ON m.organization_id = l.organization_id AND m.thread_id = l.thread_id
                  WHERE l.organization_id = $1 AND l.ticket_id = a.id
                    AND m.account_id = NULLIF($4::text, '')::uuid AND m.published_at >= $2))
ORDER BY a.last_activity DESC, a.id
LIMIT $5`

func (r *WorkStatusRepository) RecentWork(ctx context.Context, q output.WorkStatusQuery) ([]output.WorkStatusItem, error) {
	limit := q.Limit
	if limit <= 0 {
		limit = defaultRecentWorkLimit
	}
	if limit > maxRecentWorkLimit {
		limit = maxRecentWorkLimit
	}
	rows, err := r.pg.Conn(ctx).QueryContext(ctx, recentWorkQuery,
		r.org.ID(), q.Since.UTC(), strings.TrimSpace(q.ProjectID), strings.TrimSpace(q.AccountID), limit)
	if err != nil {
		return nil, fmt.Errorf("recent work: %w", err)
	}
	defer rows.Close()
	var out []output.WorkStatusItem
	for rows.Next() {
		var (
			it      output.WorkStatusItem
			members pq.StringArray
			at      time.Time
			waiting sql.NullBool
		)
		if err := rows.Scan(&it.TicketID, &it.Name, &it.Kind, &it.Status, &it.Substatus, &it.Agentic,
			&it.ProjectID, &it.ProjectName, &it.CreatorAccountID, &members,
			&it.ChatThreadID, &at, &waiting); err != nil {
			return nil, fmt.Errorf("scan recent work: %w", err)
		}
		it.MemberAccountIDs = []string(members)
		it.LastActivityAt = at
		it.AwaitingUser = waiting.Valid && waiting.Bool
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("recent work rows: %w", err)
	}
	return out, nil
}
