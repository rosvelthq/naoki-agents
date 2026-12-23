// Command service-jobsgen scans the service database and enqueues the jobs
// that the business logic says should exist but currently do not.
//
// Two job kinds are auto-detected today:
//
//   - NAOKIFILE_EVALUATION — one per linked repository whose latest
//     repo_image_builds is not yet `succeeded` and which has no QUEUED /
//     RUNNING evaluation already in flight. Mirrors the per-link enqueue
//     done by source/service/core/application/usecases/repos/enqueue_evaluation.
//
//   - EVALUATION (ticket) — one per ticket that satisfies the workable rule
//     used by services/ticketmove.EvalEnqueuer:
//
//     ticket.status = 'TO_DO'
//     AND ticket has an ACTIVE org agent assignment (tkt_ticket_agents)
//     AND tracker → project has ≥ 1 vcs_repository_links
//     AND no QUEUED / RUNNING EVALUATION job already exists for the ticket.
//
// The shape of every inserted row (kind, payload, idempotency, lock_key)
// matches the canonical Enqueue use cases byte-for-byte so this script and
// the live workers cannot drift. Re-running is safe: the partial unique
// index on jobs.idempotency WHERE status IN ('QUEUED','RUNNING') and the
// ON CONFLICT DO NOTHING clause guarantee no duplicates.
//
// Env loading mirrors service-seed: presentation .env via
// scripts/service/dotenv, merged over the current shell.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type options struct {
	dryRun       bool
	includeKinds stringSet
	dotenv       string
	includeBuilt bool // re-enqueue NAOKIFILE_EVALUATION even when a succeeded build exists
}

type repoOrgPair struct {
	repoID string
	orgID  string
}

func run(argv []string, stdout, stderr *os.File) error {
	fs := flag.NewFlagSet("service-jobsgen", flag.ContinueOnError)
	fs.SetOutput(stderr)
	help := fs.Bool("help", false, "print full usage and exit")
	dryRun := fs.Bool("dry-run", false, "print the plan, do not insert any jobs")
	only := fs.String("only", "", "comma-separated subset of {naokifile,evaluation,decomposition} (default: all)")
	includeBuilt := fs.Bool("include-built", false, "also enqueue NAOKIFILE_EVALUATION for repos that already have a succeeded repo_image_builds row")
	dotenv := fs.String("dotenv", "", "path to .env (default: presentation .env; merged like service-start)")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: service-jobsgen [flags]")
		fmt.Fprintln(stderr, "  Detects business-logic-required jobs that are missing and enqueues them.")
		fmt.Fprintln(stderr, "  Env is loaded like service-seed: presentation .env via scripts/service/dotenv, then shell.")
		fs.PrintDefaults()
	}
	if err := fs.Parse(argv); err != nil {
		return err
	}
	if *help {
		fs.Usage()
		return nil
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("service-jobsgen: unexpected positional args: %v", fs.Args())
	}

	kinds := parseKinds(*only)
	opts := options{
		dryRun:       *dryRun,
		includeKinds: kinds,
		dotenv:       *dotenv,
		includeBuilt: *includeBuilt,
	}

	env, err := presentationEnv(opts.dotenv)
	if err != nil {
		return err
	}
	databaseURL := env["INTERNAL__DATABASE_URLS__PRIMARY"]
	if databaseURL == "" {
		return errors.New("INTERNAL__DATABASE_URLS__PRIMARY is required")
	}

	ctx := context.Background()
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("ping database: %w", err)
	}

	totalDetected, totalInserted := 0, 0

	if opts.includeKinds.has("naokifile") {
		d, n, err := generateNaokifile(ctx, db, opts, stdout)
		if err != nil {
			return fmt.Errorf("naokifile: %w", err)
		}
		totalDetected += d
		totalInserted += n
	}
	if opts.includeKinds.has("evaluation") {
		d, n, err := generateEvaluation(ctx, db, opts, stdout)
		if err != nil {
			return fmt.Errorf("evaluation: %w", err)
		}
		totalDetected += d
		totalInserted += n
	}
	if opts.includeKinds.has("decomposition") {
		d, n, err := generateDecomposition(ctx, db, opts, stdout)
		if err != nil {
			return fmt.Errorf("decomposition: %w", err)
		}
		totalDetected += d
		totalInserted += n
	}

	if opts.dryRun {
		fmt.Fprintf(stdout, "dry-run: %d job(s) detected, 0 inserted\n", totalDetected)
	} else {
		fmt.Fprintf(stdout, "done: %d detected, %d inserted (skipped %d already present)\n",
			totalDetected, totalInserted, totalDetected-totalInserted)
	}
	return nil
}

// generateNaokifile finds linked repos that need a NAOKIFILE_EVALUATION and
// enqueues one each. The query mirrors the use-case rule: skip repos with a
// succeeded repo_image_builds (unless --include-built) and skip repos that
// already have a non-terminal job in flight.
func generateNaokifile(ctx context.Context, db *sql.DB, opts options, stdout *os.File) (detected, inserted int, err error) {
	const baseQuery = `
		SELECT DISTINCT vrl.repository_id::text, vrl.organization_id::text
		FROM vcs_links vrl
		WHERE NOT EXISTS (
			SELECT 1 FROM orc_jobs j
			WHERE j.kind = 'NAOKIFILE_EVALUATION'
			  AND j.status IN ('QUEUED','RUNNING')
			  AND j.idempotency = 'org:' || vrl.organization_id::text || ':repo:' || vrl.repository_id::text || ':naokifile-evaluation'
		)`
	const buildFilter = `
		AND NOT EXISTS (
			SELECT 1 FROM wsp_image_builds rib
			WHERE rib.repository_id = vrl.repository_id
			  AND rib.status = 'succeeded'
		)`

	query := baseQuery
	if !opts.includeBuilt {
		query += buildFilter
	}
	query += " ORDER BY 1"

	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return 0, 0, fmt.Errorf("scan: %w", err)
	}
	defer rows.Close()

	var pairs []repoOrgPair
	for rows.Next() {
		var p repoOrgPair
		if err := rows.Scan(&p.repoID, &p.orgID); err != nil {
			return 0, 0, fmt.Errorf("scan row: %w", err)
		}
		pairs = append(pairs, p)
	}
	if err := rows.Err(); err != nil {
		return 0, 0, err
	}

	detected = len(pairs)
	fmt.Fprintf(stdout, "naokifile: %d repo(s) need NAOKIFILE_EVALUATION\n", detected)
	for _, p := range pairs {
		fmt.Fprintf(stdout, "  - repo:%s (org:%s)\n", p.repoID, p.orgID)
	}
	if opts.dryRun || detected == 0 {
		return detected, 0, nil
	}

	for _, p := range pairs {
		ok, err := insertNaokifileJob(ctx, db, p.repoID, p.orgID)
		if err != nil {
			return detected, inserted, fmt.Errorf("enqueue repo %s org %s: %w", p.repoID, p.orgID, err)
		}
		if ok {
			inserted++
		}
	}
	fmt.Fprintf(stdout, "naokifile: inserted %d job(s)\n", inserted)
	return detected, inserted, nil
}

// generateEvaluation finds tickets that satisfy the workable rule and have
// no in-flight EVALUATION job, then enqueues one each. The lock_key is
// `project:<id>` so two evaluations on the same project never run
// concurrently — same contract as enqueue_use_case.
func generateEvaluation(ctx context.Context, db *sql.DB, opts options, stdout *os.File) (detected, inserted int, err error) {
	// Tracker → first project (ORDER BY p.name) → ≥ 1 link. Match the live
	// use case's "first project" semantics — see projectrepository List.
	const query = `
		SELECT t.id::text, tt.project_id::text, tt.organization_id::text
		FROM tkt_tickets t
		JOIN tkt_trackers tt ON tt.id = t.ticket_tracker_id
		WHERE t.status = 'TO_DO'
		  AND EXISTS (
		      SELECT 1 FROM tkt_ticket_agents ta
		      JOIN org_agents a ON a.id = ta.agent_id
		      WHERE ta.ticket_id = t.id AND a.status = 'ACTIVE'
		  )
		  AND EXISTS (
		      SELECT 1 FROM vcs_links vrl
		      WHERE vrl.organization_id = tt.organization_id
		        AND vrl.project_id = tt.project_id
		  )
		  AND NOT EXISTS (
		      SELECT 1 FROM orc_jobs j
		      WHERE j.kind = 'TICKETS_EVALUATION'
		        AND j.status IN ('QUEUED','RUNNING')
		        AND j.idempotency = 'org:' || tt.organization_id::text || ':ticket:' || t.id::text || ':tickets_evaluation'
		  )
		ORDER BY t.id`

	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return 0, 0, fmt.Errorf("scan: %w", err)
	}
	defer rows.Close()

	type pair struct{ ticketID, projectID, orgID string }
	var pairs []pair
	for rows.Next() {
		var p pair
		if err := rows.Scan(&p.ticketID, &p.projectID, &p.orgID); err != nil {
			return 0, 0, fmt.Errorf("scan row: %w", err)
		}
		pairs = append(pairs, p)
	}
	if err := rows.Err(); err != nil {
		return 0, 0, err
	}

	detected = len(pairs)
	fmt.Fprintf(stdout, "evaluation: %d ticket(s) need TICKETS_EVALUATION\n", detected)
	for _, p := range pairs {
		fmt.Fprintf(stdout, "  - ticket:%s (project:%s)\n", p.ticketID, p.projectID)
	}
	if opts.dryRun || detected == 0 {
		return detected, 0, nil
	}

	for _, p := range pairs {
		ok, err := insertEvaluationJob(ctx, db, p.ticketID, p.projectID, p.orgID)
		if err != nil {
			return detected, inserted, fmt.Errorf("enqueue ticket %s: %w", p.ticketID, err)
		}
		if ok {
			inserted++
		}
	}
	fmt.Fprintf(stdout, "evaluation: inserted %d job(s)\n", inserted)
	return detected, inserted, nil
}

// insertNaokifileJob inserts a NAOKIFILE_EVALUATION row matching the shape
// produced by repos/enqueue_evaluation.UseCase.Execute. Returns true when a
// new row landed; false when ON CONFLICT swallowed the insert (a concurrent
// in-flight job already covers this repo).
func insertNaokifileJob(ctx context.Context, db *sql.DB, repositoryID, orgID string) (bool, error) {
	jobKey := orgScopedKey(orgID, "repo:"+repositoryID+":naokifile-evaluation")
	lockKey := orgScopedKey(orgID, "repo:"+repositoryID)
	payload, err := json.Marshal(map[string]string{"repository_id": repositoryID})
	if err != nil {
		return false, fmt.Errorf("marshal payload: %w", err)
	}
	return insertJob(ctx, db, "NAOKIFILE_EVALUATION", orgID, payload, jobKey, lockKey, []string{"repo:" + repositoryID})
}

// generateDecomposition finds tickets whose latest ticket_evaluations row
// has verdict COMPLEX, with no in-flight DECOMPOSITION job, and whose
// CHILD_OF ancestor depth is below the cap. Idempotency key
// `ticket:<id>:decomposition`, lock key `project:<id>` — matches the
// apply use case so Pool/jobsgen agree.
//
// Depth cap: applydecomposition.MaxDecompositionDepth (= 1). The walk is
// bounded by `cap` hops via a recursive CTE so a corrupted ancestry
// cycle cannot loop.
func generateDecomposition(ctx context.Context, db *sql.DB, opts options, stdout *os.File) (detected, inserted int, err error) {
	const maxDepth = 1
	// The CTE walks ancestors of each candidate ticket up to maxDepth+1
	// hops. We refuse if depth >= maxDepth (i.e. children would be at
	// depth >= maxDepth+1).
	const query = `
		WITH RECURSIVE latest_eval AS (
			SELECT DISTINCT ON (te.ticket_id)
				te.ticket_id, te.id AS evaluation_id, te.payload->>'Verdict' AS verdict
			FROM tkt_events te
			WHERE te.kind = 'EVALUATION'
			ORDER BY te.ticket_id, te.created_at DESC, te.id DESC
		),
		ancestor_depth AS (
			SELECT t.id AS ticket_id, 0 AS depth
			FROM tkt_tickets t
			UNION ALL
			SELECT a.ticket_id, a.depth + 1
			FROM ancestor_depth a
			JOIN tkt_relations tr
				ON tr.from_ticket_id = a.ticket_id AND tr.type = 'CHILD_OF'
			WHERE a.depth < $1
		),
		max_depth AS (
			SELECT ticket_id, MAX(depth) AS depth FROM ancestor_depth GROUP BY ticket_id
		)
		SELECT t.id::text, le.evaluation_id::text, tt.project_id::text, tt.organization_id::text
		FROM tkt_tickets t
		JOIN latest_eval le ON le.ticket_id = t.id AND le.verdict = 'COMPLEX'
		JOIN tkt_trackers tt ON tt.id = t.ticket_tracker_id
		LEFT JOIN max_depth md ON md.ticket_id = t.id
		WHERE COALESCE(md.depth, 0) < $1
		  AND NOT EXISTS (
		      SELECT 1 FROM orc_jobs j
		      WHERE j.kind = 'DECOMPOSITION'
		        AND j.status IN ('QUEUED','RUNNING')
		        AND j.idempotency = 'org:' || tt.organization_id::text || ':ticket:' || t.id::text || ':decomposition'
		  )
		ORDER BY t.id`

	rows, err := db.QueryContext(ctx, query, maxDepth)
	if err != nil {
		return 0, 0, fmt.Errorf("scan: %w", err)
	}
	defer rows.Close()

	type triple struct{ ticketID, evalID, projectID, orgID string }
	var triples []triple
	for rows.Next() {
		var p triple
		if err := rows.Scan(&p.ticketID, &p.evalID, &p.projectID, &p.orgID); err != nil {
			return 0, 0, fmt.Errorf("scan row: %w", err)
		}
		triples = append(triples, p)
	}
	if err := rows.Err(); err != nil {
		return 0, 0, err
	}

	detected = len(triples)
	fmt.Fprintf(stdout, "decomposition: %d ticket(s) need DECOMPOSITION\n", detected)
	for _, p := range triples {
		fmt.Fprintf(stdout, "  - ticket:%s (eval:%s, project:%s)\n", p.ticketID, p.evalID, p.projectID)
	}
	if opts.dryRun || detected == 0 {
		return detected, 0, nil
	}

	for _, p := range triples {
		ok, err := insertDecompositionJob(ctx, db, p.ticketID, p.evalID, p.projectID, p.orgID)
		if err != nil {
			return detected, inserted, fmt.Errorf("enqueue ticket %s: %w", p.ticketID, err)
		}
		if ok {
			inserted++
		}
	}
	fmt.Fprintf(stdout, "decomposition: inserted %d job(s)\n", inserted)
	return detected, inserted, nil
}

// insertDecompositionJob inserts a DECOMPOSITION row matching the
// payload shape produced by evaluation/apply.UseCase.enqueueFollowUp
// (the live producer). Idempotency key `ticket:<id>:decomposition`,
// lock key `project:<id>`.
func insertDecompositionJob(ctx context.Context, db *sql.DB, ticketID, evaluationID, projectID, orgID string) (bool, error) {
	jobKey := orgScopedKey(orgID, "ticket:"+ticketID+":decomposition")
	lockKey := orgScopedKey(orgID, "project:"+projectID)
	payload, err := json.Marshal(map[string]string{
		"ticket_id":      ticketID,
		"evaluation_ref": evaluationID,
	})
	if err != nil {
		return false, fmt.Errorf("marshal payload: %w", err)
	}
	return insertJob(ctx, db, "DECOMPOSITION", orgID, payload, jobKey, lockKey, []string{"ticket:" + ticketID})
}

// insertEvaluationJob inserts an EVALUATION row matching the shape produced
// by jobs/enqueue.UseCase.Execute.
func insertEvaluationJob(ctx context.Context, db *sql.DB, ticketID, projectID, orgID string) (bool, error) {
	jobKey := orgScopedKey(orgID, "ticket:"+ticketID+":tickets_evaluation")
	lockKey := orgScopedKey(orgID, "project:"+projectID)
	payload, err := json.Marshal(map[string][]string{"tickets": {ticketID}})
	if err != nil {
		return false, fmt.Errorf("marshal payload: %w", err)
	}
	return insertJob(ctx, db, "TICKETS_EVALUATION", orgID, payload, jobKey, lockKey, []string{"ticket:" + ticketID, "project:" + projectID})
}

// orgScopedKey mirrors jobenqueue.OrgScopedKey so jobsgen rows match jobdispatch.
func orgScopedKey(orgID, key string) string {
	orgID = strings.TrimSpace(orgID)
	key = strings.TrimSpace(key)
	if orgID == "" || key == "" {
		return key
	}
	prefix := "org:" + orgID + ":"
	if strings.HasPrefix(key, prefix) {
		return key
	}
	return prefix + key
}

// insertJob is the shared INSERT path. The ON CONFLICT clause matches the
// partial unique index `jobs_one_open_per_idempotency_idx` so a re-run is a no-op
// when an active row already exists for the key.
// keys are the queue keys the live enqueue declares for the kind (job.TicketKey,
// job.ProjectKey, job.RepositoryKey).
func insertJob(ctx context.Context, db *sql.DB, kind, orgID string, payload []byte, jobKey, lockKey string, keys []string) (bool, error) {
	const q = `
		INSERT INTO orc_jobs (
			organization_id, kind, payload, idempotency, lock_key, keys,
			status, attempt, max_attempts, created_at, updated_at
		) VALUES (NULLIF($1, '')::uuid, $2, $3, $4, NULLIF($5, ''), $6::text[], 'QUEUED', 1, 3, now(), now())
		ON CONFLICT (idempotency)
			WHERE idempotency IS NOT NULL AND status IN ('QUEUED', 'RUNNING')
			DO NOTHING
		RETURNING id`
	var id string
	err := db.QueryRowContext(ctx, q, orgID, kind, payload, jobKey, lockKey, keys).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("insert job: %w", err)
	}
	return true, nil
}

// presentationEnv loads the same key/value map service-start would pass to a
// child: shell environment with presentation .env applied on top
// (service-dotenv json). Mirrors scripts/service/seed.
func presentationEnv(dotenvFlag string) (map[string]string, error) {
	root, err := gitTopLevel()
	if err != nil {
		return nil, fmt.Errorf("git top-level: %w", err)
	}
	path := dotenvFlag
	if path == "" {
		path = filepath.Join(root, "source", "service", "presentation", "service", ".env")
	}
	path = filepath.Clean(path)
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}

	dotenvDir := filepath.Join(root, "scripts", "service", "dotenv")
	out, err := exec.Command("go", "run", "-C", dotenvDir, ".", "--file", path, "json").Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return nil, fmt.Errorf("service-dotenv: %w: %s", err, ee.Stderr)
		}
		return nil, fmt.Errorf("service-dotenv: %w", err)
	}
	var fromFile map[string]string
	if err := json.Unmarshal(out, &fromFile); err != nil {
		return nil, fmt.Errorf("service-dotenv json: %w", err)
	}

	envMap := make(map[string]string)
	for _, e := range os.Environ() {
		k, v, ok := strings.Cut(e, "=")
		if ok {
			envMap[k] = v
		}
	}
	for k, v := range fromFile {
		envMap[k] = v
	}
	return envMap, nil
}

func gitTopLevel() (string, error) {
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", err
	}
	return filepath.Clean(strings.TrimSpace(string(out))), nil
}

// stringSet is a tiny helper for --only parsing.
type stringSet map[string]struct{}

func (s stringSet) has(k string) bool { _, ok := s[k]; return ok }

func parseKinds(raw string) stringSet {
	s := stringSet{}
	if raw == "" {
		s["naokifile"] = struct{}{}
		s["evaluation"] = struct{}{}
		s["decomposition"] = struct{}{}
		return s
	}
	for _, part := range strings.Split(raw, ",") {
		p := strings.TrimSpace(part)
		if p != "" {
			s[p] = struct{}{}
		}
	}
	return s
}
