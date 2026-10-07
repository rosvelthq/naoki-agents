package messages

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/lib/pq"
	"naokiagents/services/conversations"
	"naokiagents/services/conversations/internal/store"
)

type Queries struct{ db *sql.DB }

func New(db *sql.DB) *Queries { return &Queries{db: db} }
func (q *Queries) List(ctx context.Context, in conversations.List) (conversations.Page, error) {
	limit := in.Limit
	if limit == 0 {
		limit = 100
	}
	rows, err := q.db.QueryContext(ctx, store.HistoryCTE+` SELECT `+store.MessageColumns+` FROM history h JOIN thr_messages m ON m.organization_id=h.organization_id AND m.id=h.id WHERE h.position>$3 ORDER BY h.position LIMIT $4`, in.OrganizationID, in.ThreadID, in.AfterPosition, limit+1)
	if err != nil {
		return conversations.Page{}, store.Wrap("list messages", err)
	}
	defer rows.Close()
	var all []conversations.Message
	for rows.Next() {
		m, err := store.ScanMessage(rows)
		if err != nil {
			return conversations.Page{}, err
		}
		all = append(all, m)
	}
	if err := rows.Err(); err != nil {
		return conversations.Page{}, store.Wrap("list message rows", err)
	}
	p := conversations.Page{Messages: all}
	if len(all) > limit {
		p.Messages = all[:limit]
		p.Next = *p.Messages[len(p.Messages)-1].Position
	}
	return p, nil
}
func (q *Queries) Get(ctx context.Context, in conversations.GetMessage) (conversations.Message, error) {
	return store.ScanMessage(q.db.QueryRowContext(ctx, `SELECT `+store.MessageColumns+` FROM thr_messages m WHERE m.organization_id=$1 AND (NULLIF($2,'')::uuid IS NULL OR m.thread_id=NULLIF($2,'')::uuid) AND m.id=$3`, in.OrganizationID, in.ThreadID, in.MessageID))
}

// State derives the thread's current mode and agent from its last state
// events across the fork lineage. Positions keep growing across a fork, so the
// highest position is the latest event. The open turn is running until a
// turn_ended for it shows up in the lineage, provided it started one: on
// ASSISTANT and CHAT threads every published user row opens a turn, while on a
// DISCUSSION a comment does only once an agent answers it (a plain human
// comment never runs, and never ends).
func (q *Queries) State(ctx context.Context, in conversations.GetThread) (conversations.ThreadState, error) {
	var mode, agent, openTurn sql.NullString
	var interrupt sql.NullInt64
	var ended, started bool
	err := q.db.QueryRowContext(ctx, store.LineageCTE+`, state AS (
		SELECT
		  (SELECT e.payload->'view'->>'mode' FROM lineage l CROSS JOIN LATERAL (
		     SELECT m.payload, m.position FROM thr_messages m
		     WHERE m.organization_id=l.organization_id AND m.thread_id=l.id AND m.position IS NOT NULL
		       AND m.position<=l.max_position AND m.type='event' AND m.payload->'view'->>'kind'='mode_changed'
		     ORDER BY m.position DESC LIMIT 1) e ORDER BY e.position DESC LIMIT 1) AS mode,
		  (SELECT e.payload->'view'->>'toAgent' FROM lineage l CROSS JOIN LATERAL (
		     SELECT m.payload, m.position FROM thr_messages m
		     WHERE m.organization_id=l.organization_id AND m.thread_id=l.id AND m.position IS NOT NULL
		       AND m.position<=l.max_position AND m.type='event' AND m.payload->'view'->>'kind'='agent_switched'
		     ORDER BY m.position DESC LIMIT 1) e ORDER BY e.position DESC LIMIT 1) AS agent,
		  (SELECT e.id FROM lineage l CROSS JOIN LATERAL (
		     SELECT m.id, m.position FROM thr_messages m
		     WHERE m.organization_id=l.organization_id AND m.thread_id=l.id AND m.position IS NOT NULL
		       AND m.position<=l.max_position AND m.type='user'
		     ORDER BY m.position DESC LIMIT 1) e ORDER BY e.position DESC LIMIT 1) AS open_turn,
		  (SELECT e.position FROM lineage l CROSS JOIN LATERAL (
		     SELECT m.position FROM thr_messages m
		     WHERE m.organization_id=l.organization_id AND m.thread_id=l.id AND m.position IS NOT NULL
		       AND m.position<=l.max_position AND m.type='event' AND m.payload->'view'->>'kind'='interrupt_requested'
		     ORDER BY m.position DESC LIMIT 1) e ORDER BY e.position DESC LIMIT 1) AS interrupt_position)
		SELECT s.mode, s.agent, s.open_turn::text, s.interrupt_position,
		  EXISTS (
		    SELECT 1 FROM lineage l JOIN thr_messages m
		      ON m.organization_id=l.organization_id AND m.thread_id=l.id AND m.turn_id=s.open_turn
		    WHERE m.position IS NOT NULL AND m.position<=l.max_position
		      AND m.type='event' AND m.payload->'view'->>'kind'='turn_ended'),
		  (SELECT t.type IN ('ASSISTANT','CHAT') FROM thr_threads t WHERE t.organization_id=$1 AND t.id=$2)
		  OR EXISTS (
		    SELECT 1 FROM lineage l JOIN thr_messages m
		      ON m.organization_id=l.organization_id AND m.thread_id=l.id AND m.turn_id=s.open_turn
		    WHERE m.position IS NOT NULL AND m.position<=l.max_position
		      AND m.type IN ('assistant','tool_result'))
		FROM state s`,
		in.OrganizationID, in.ThreadID).Scan(&mode, &agent, &openTurn, &interrupt, &ended, &started)
	if err != nil {
		return conversations.ThreadState{}, store.Wrap("thread state", err)
	}
	st := conversations.ThreadState{Mode: mode.String, AgentID: agent.String, OpenTurnID: openTurn.String, LastInterruptPosition: interrupt.Int64}
	if started && !ended {
		st.RunningTurnID = st.OpenTurnID
	}
	return st, nil
}

// LatestEvents walks each thread's fork lineage (tagged with the thread it
// started from) and keeps that thread's newest published event of the kind.
// The newest event row of a thread comes from the (thread, position) index,
// so the cost is one short backward scan per thread.
func (q *Queries) LatestEvents(ctx context.Context, in conversations.LatestEvents) (map[string]conversations.Message, error) {
	rows, err := q.db.QueryContext(ctx, `WITH RECURSIVE lineage AS (
		SELECT t.organization_id,t.id AS root,t.id,t.forked_from_thread_id,t.forked_at_position,9223372036854775807::bigint AS max_position
		FROM thr_threads t WHERE t.organization_id=$1 AND t.id=ANY($2::uuid[])
		UNION ALL
		SELECT p.organization_id,l.root,p.id,p.forked_from_thread_id,p.forked_at_position,LEAST(l.max_position,l.forked_at_position)
		FROM thr_threads p JOIN lineage l ON p.organization_id=l.organization_id AND p.id=l.forked_from_thread_id
	)
	SELECT DISTINCT ON (l.root) l.root::text,`+store.MessageColumns+`
	FROM lineage l CROSS JOIN LATERAL (
		SELECT `+store.MessageColumns+` FROM thr_messages m
		WHERE m.organization_id=l.organization_id AND m.thread_id=l.id AND m.position IS NOT NULL
		  AND m.position<=l.max_position AND m.type='event' AND m.payload->'view'->>'kind'=$3
		ORDER BY m.position DESC LIMIT 1) m
	ORDER BY l.root, m.position DESC`, in.OrganizationID, pq.Array(in.ThreadIDs), string(in.Kind))
	if err != nil {
		return nil, store.Wrap("latest events", err)
	}
	defer rows.Close()
	out := make(map[string]conversations.Message, len(in.ThreadIDs))
	for rows.Next() {
		var root string
		m, err := store.ScanMessage(rootScanner{rows: rows, root: &root})
		if err != nil {
			return nil, err
		}
		out[root] = m
	}
	if err := rows.Err(); err != nil {
		return nil, store.Wrap("latest event rows", err)
	}
	return out, nil
}

// rootScanner reads the leading thread column of a LatestEvents row before
// handing the message columns to ScanMessage.
type rootScanner struct {
	rows *sql.Rows
	root *string
}

func (s rootScanner) Scan(dest ...any) error {
	return s.rows.Scan(append([]any{s.root}, dest...)...)
}

func (q *Queries) Queued(ctx context.Context, in conversations.Queued) ([]conversations.Message, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT `+store.MessageColumns+` FROM thr_messages m WHERE m.organization_id=$1 AND m.thread_id=$2 AND m.position IS NULL ORDER BY m.created_at,m.id`, in.OrganizationID, in.ThreadID)
	if err != nil {
		return nil, store.Wrap("list queued messages", err)
	}
	defer rows.Close()
	var out []conversations.Message
	for rows.Next() {
		m, err := store.ScanMessage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, store.Wrap("list queued message rows", err)
	}
	return out, nil
}
func (q *Queries) ReplacePayload(ctx context.Context, in conversations.ReplacePayload) (conversations.Message, error) {
	payload, err := json.Marshal(in.Payload)
	if err != nil {
		return conversations.Message{}, store.Wrap("encode replacement payload", err)
	}
	if payload, err = store.CleanJSON(payload); err != nil {
		return conversations.Message{}, store.Wrap("clean replacement payload", err)
	}
	return store.ScanMessage(q.db.QueryRowContext(ctx, `UPDATE thr_messages SET payload=$4 WHERE organization_id=$1 AND (NULLIF($2,'')::uuid IS NULL OR thread_id=NULLIF($2,'')::uuid) AND id=$3 RETURNING `+store.MessageReturningColumns, in.OrganizationID, in.ThreadID, in.MessageID, payload))
}
