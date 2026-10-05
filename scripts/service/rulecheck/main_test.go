package main

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCollect_FindsEachRule(t *testing.T) {
	t.Parallel()
	root := t.TempDir()

	write(t, root, "source/service/core/application/usecases/tickets/resources/tickets/create/create_execute.go",
		`package create
import (
	_ "naokiagents/service/core/application/services/ticketmove"
	_ "naokiagents/service/core/application/usecases/projects/resources/projects/create"
	_ "naokiagents/service/core/application/usecases/workspace/library/shell"
)`)
	write(t, root, "source/service/core/application/services/projects/service.go",
		`package projects
import (
	"log"
	_ "naokiagents/service/core/application/usecases/projects/resources/projects/create"
)
var _ = log.Printf`)
	write(t, root, "source/service/core/domain/utilities/array/array.go", `package array`)
	write(t, root, "source/service/core/application/usecases/tickets/resources/tickets/create/create_test.go",
		`package create
import _ "naokiagents/service/core/application/services/ticketmove"`)

	got, err := Collect(root)
	if err != nil {
		t.Fatal(err)
	}

	wantRules := map[string]int{
		"usecase-imports-concrete-service": 1,
		"usecase-imports-usecase":          1, // library import is allowed, leaf import is not
		"service-imports-usecase":          1,
		"core-imports-log":                 1,
		"service-root-filename":            1,
		"forbidden-dir-name":               1,
	}
	counts := map[string]int{}
	for _, v := range got {
		counts[v.Rule]++
	}
	for rule, want := range wantRules {
		if counts[rule] != want {
			t.Errorf("rule %s: got %d violations, want %d (all: %v)", rule, counts[rule], want, got)
		}
	}
	if len(got) != 6 {
		t.Errorf("total violations: got %d, want 6: %v", len(got), got)
	}
}

func TestDiff_SplitsNewAndFixed(t *testing.T) {
	t.Parallel()
	current := []Violation{
		{Rule: "core-imports-log", Path: "a.go", Detail: "log"},
		{Rule: "service-root-filename", Path: "b/service.go"},
	}
	baseline := map[string]bool{
		current[0].Key():           true,
		"forbidden-dir-name\tgone": true,
	}

	fresh, fixed := Diff(current, baseline)
	if len(fresh) != 1 || fresh[0].Rule != "service-root-filename" {
		t.Fatalf("fresh: got %v", fresh)
	}
	if len(fixed) != 1 || fixed[0] != "forbidden-dir-name\tgone" {
		t.Fatalf("fixed: got %v", fixed)
	}
}

// TestCollect_FindsNewRules gives every rule added for the services migration
// one violating case and one allowed case. A rule that cannot distinguish the
// two is worse than no rule: it turns into noise nobody reads.
func TestCollect_FindsNewRules(t *testing.T) {
	t.Parallel()
	root := t.TempDir()

	// library-imports-port + library-imports-service + library-imports-usecase:
	// violating.
	write(t, root, "source/service/core/application/library/jobs/enqueue/enqueue.go",
		`package enqueue
import (
	_ "naokiagents/service/core/application/library/jobs/payload"
	_ "naokiagents/service/core/application/services/agentloop"
	_ "naokiagents/service/core/application/usecases/vcs/capabilities/webhooks/push"
	_ "naokiagents/service/core/domain/ticket"
	_ "naokiagents/service/core/ports/output/jobqueue"
)`)
	// The three library rules: allowed — domain, contract types (the sanctioned
	// way to reach a service) and a sibling under the same library tree.
	write(t, root, "source/service/core/application/library/jobs/payload/payload.go",
		`package payload
import (
	_ "naokiagents/service/core/application/interfaces"
	_ "naokiagents/service/core/application/library/jobs/enqueue"
	_ "naokiagents/service/core/domain/ticket"
)`)

	// adapter-imports-service + adapter-service-locator: violating.
	write(t, root, "source/service/adapters/httpapi/platform/handlers/tickets/transition.go",
		`package tickets
import (
	"naokiagents/service/core/application/services/ticketmove"
	"naokiagents/service/infrastructure/di"
)
func handle(s *di.Scope) { _ = di.MustGet[*ticketmove.Service](s) }`)
	// adapter-imports-service + adapter-service-locator: allowed — enters
	// through a use case, and MustGet on a package that is not ours.
	write(t, root, "source/service/adapters/httpapi/platform/handlers/tickets/list.go",
		`package tickets
import _ "naokiagents/service/core/application/usecases/tickets/resources/tickets/list"
func resolve(s any) any { return goxdi.MustGet[int](s) }`)
	// adapter-service-locator: an alias does not hide the container.
	write(t, root, "source/service/adapters/workers/execution/handler.go",
		`package execution
import dii "naokiagents/service/infrastructure/di"
func run(s *dii.Scope) { _ = dii.MustGet[int](s) }`)
	// adapter-service-locator: allowed — presentation/ is the composition root.
	write(t, root, "source/service/presentation/service/wire.go",
		`package service
import "naokiagents/service/infrastructure/di"
func wire(s *di.Scope) { _ = di.MustGet[int](s) }`)

	// usecase-tree-shape + slice-without-test: allowed — four segments below
	// usecases/, classification present, test alongside. Use cases may hold ports.
	write(t, root, "source/service/core/application/usecases/tickets/resources/tickets/create/create_ticket_execute.go",
		`package create
import _ "naokiagents/service/core/ports/output/ticketrepository"`)
	write(t, root, "source/service/core/application/usecases/tickets/resources/tickets/create/create_ticket_test.go",
		`package create`)
	// usecase-tree-shape: violating — no classification segment.
	write(t, root, "source/service/core/application/usecases/slack/oauth/start/start_slack_oauth_execute.go", `package start`)
	write(t, root, "source/service/core/application/usecases/slack/oauth/start/start_slack_oauth_test.go", `package start`)
	// usecase-tree-shape: violating — classification present, {subject} missing.
	write(t, root, "source/service/core/application/usecases/tickets/capabilities/publishticket/publishticket_execute.go", `package publishticket`)
	write(t, root, "source/service/core/application/usecases/tickets/capabilities/publishticket/publishticket_test.go", `package publishticket`)
	// slice-without-test: violating — conforming path, no {prefix}_test.go.
	write(t, root, "source/service/core/application/usecases/vcs/resources/links/delete/delete_link_execute.go", `package delete`)

	got, err := Collect(root)
	if err != nil {
		t.Fatal(err)
	}

	wantRules := map[string]int{
		"library-imports-port":    1,
		"library-imports-service": 1,
		"library-imports-usecase": 1,
		"adapter-imports-service": 1,
		"adapter-service-locator": 2, // plain import and alias; not presentation, not goxdi
		"usecase-tree-shape":      2,
		"slice-without-test":      1,
	}
	counts := map[string]int{}
	for _, v := range got {
		counts[v.Rule]++
	}
	for rule, want := range wantRules {
		if counts[rule] != want {
			t.Errorf("rule %s: got %d violations, want %d (all: %v)", rule, counts[rule], want, got)
		}
	}
	if len(got) != 9 {
		t.Errorf("total violations: got %d, want 9: %v", len(got), got)
	}
}

func TestCollect_ServiceLocatorDetailNamesTheAlias(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	write(t, root, "source/service/adapters/workers/execution/handler.go",
		`package execution
import dii "naokiagents/service/infrastructure/di"
func run(s *dii.Scope) { _ = dii.MustGet[int](s) }`)

	got, err := Collect(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Detail != "dii.MustGet" {
		t.Fatalf("got %v, want one adapter-service-locator with detail dii.MustGet", got)
	}
}

func TestDedupe_CollapsesRepeatedKeys(t *testing.T) {
	t.Parallel()
	// Directory-keyed rules fire once per file in the directory; the baseline
	// must carry one entry per key or -update writes duplicate lines.
	in := []Violation{
		{Rule: "usecase-tree-shape", Path: "a/b"},
		{Rule: "usecase-tree-shape", Path: "a/b"},
		{Rule: "usecase-tree-shape", Path: "a/c"},
	}
	got := dedupe(in)
	if len(got) != 2 || got[0].Path != "a/b" || got[1].Path != "a/c" {
		t.Fatalf("got %v, want one entry per key", got)
	}
}

// TestCollect_NewTreeRules covers the destination layout: the strangler
// direction, the service graph, the composition root, and the shape of a
// service. These rules are born with zero real violations — source/services/
// does not exist yet — so this test and the manual injection are the only
// evidence they work at all.
func TestCollect_NewTreeRules(t *testing.T) {
	t.Parallel()
	root := t.TempDir()

	write(t, root, "source/services/ecosystem/go.mod", "module naokiagents/services/ecosystem\n\ngo 1.23.0\n")
	write(t, root, "source/services/tickets/go.mod", "module naokiagents/services/tickets\n\ngo 1.23.0\n")
	write(t, root, "source/services/billing/go.mod", "module naokiagents/services/billing\n\ngo 1.23.0\n")

	// service-graph-cycle: violating — ecosystem <-> tickets, both directions.
	write(t, root, "source/services/ecosystem/ecosystem.go",
		`package ecosystem
import _ "naokiagents/services/tickets"`)
	write(t, root, "source/services/tickets/tickets.go",
		`package tickets
import "naokiagents/services/ecosystem"
type Provisioner interface{ Provision(spec ecosystem.Spec) error }`)
	// service-graph-cycle + concrete-outside-host: allowed — a one-way edge,
	// and naming a contract type is not building a concrete one.
	write(t, root, "source/services/billing/billing.go",
		`package billing
import "naokiagents/services/ecosystem"
var _ ecosystem.Spec`)

	// new-imports-legacy: violating — the new tree reaching back into the old.
	write(t, root, "source/services/ecosystem/internal/store/store.go",
		`package store
import _ "naokiagents/service/core/domain/environment"`)
	// new-imports-legacy: violating in platform/ too, not only services/.
	write(t, root, "source/platform/ids/ids.go",
		`package ids
import _ "naokiagents/service/infrastructure/postgresql"`)

	// concrete-outside-host: violating — a consumer building another service.
	write(t, root, "source/services/billing/internal/wire.go",
		`package internal
import "naokiagents/services/ecosystem"
func build(db any) any { return ecosystem.New(db) }`)
	// concrete-outside-host: allowed — host/ is the composition root.
	write(t, root, "source/host/wire.go",
		`package host
import "naokiagents/services/ecosystem"
func wire(db any) any { return ecosystem.New(db) }`)
	// new-imports-legacy + concrete-outside-host: allowed — the bridge step 02
	// installs. The old tree may call the new one and wire the remote client;
	// that seam is the whole point of the strangler.
	write(t, root, "source/service/adapters/environments/microvm/client.go",
		`package microvm
import "naokiagents/services/ecosystem"
func dial(url string) any { return ecosystem.NewRemote(url) }`)

	// service-shape: violating — a service with no root package file.
	write(t, root, "source/services/broken/go.mod", "module naokiagents/services/broken\n\ngo 1.23.0\n")

	got, err := Collect(root)
	if err != nil {
		t.Fatal(err)
	}

	wantRules := map[string]int{
		"new-imports-legacy":    2, // services/ and platform/
		"service-graph-cycle":   2, // both imports that close the cycle
		"concrete-outside-host": 1, // billing, not host, not the bridge
		"service-shape":         1, // broken/ has no broken.go
	}
	counts := map[string]int{}
	for _, v := range got {
		counts[v.Rule]++
	}
	for rule, want := range wantRules {
		if counts[rule] != want {
			t.Errorf("rule %s: got %d violations, want %d (all: %v)", rule, counts[rule], want, got)
		}
	}
	if len(got) != 6 {
		t.Errorf("total violations: got %d, want 6: %v", len(got), got)
	}
}

// TestCollect_ServiceModuleComesFromGoMod pins the reason the graph rules read
// each service's go.mod instead of assuming the directory mirrors the module
// path: step 02 has not picked a module name yet, and a rule that guesses wrong
// is a rule that silently never fires.
func TestCollect_ServiceModuleComesFromGoMod(t *testing.T) {
	t.Parallel()
	root := t.TempDir()

	write(t, root, "source/services/agents/go.mod", "module naokiagents/agentruntime\n\ngo 1.23.0\n")
	write(t, root, "source/services/ecosystem/go.mod", "module naokiagents/eco/v2\n\ngo 1.23.0\n")
	write(t, root, "source/services/agents/agents.go",
		`package agents
import _ "naokiagents/eco/v2"`)
	write(t, root, "source/services/ecosystem/ecosystem.go",
		`package ecosystem
import _ "naokiagents/agentruntime"`)

	got, err := Collect(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %v, want both imports reported as service-graph-cycle", got)
	}
	for _, v := range got {
		if v.Rule != "service-graph-cycle" {
			t.Errorf("unexpected rule %s at %s", v.Rule, v.Path)
		}
	}
}

// TestCollect_NoTreeIsAnError guards the mode where every tree is missing:
// silently reporting a clean run would be the worst possible answer.
func TestCollect_NoTreeIsAnError(t *testing.T) {
	t.Parallel()
	if _, err := Collect(t.TempDir()); err == nil {
		t.Fatal("want an error when no source tree exists, got nil")
	}
}

// TestCollect_PresentationImportsUsecaseLibrary pins the rule that keeps a CLI
// out of a use case's internals, and pins what it must NOT catch: importing the
// use case itself is what a composition root does.
func TestCollect_PresentationImportsUsecaseLibrary(t *testing.T) {
	t.Parallel()
	root := t.TempDir()

	write(t, root, "source/service/presentation/nkfile/cmd_up.go",
		`package main
import _ "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/process/library"`)
	write(t, root, "source/service/presentation/service/internal/bootstrap/composition/register.go",
		`package composition
import _ "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/process"`)

	got, err := Collect(root)
	if err != nil {
		t.Fatal(err)
	}

	var caught []Violation
	for _, v := range got {
		if v.Rule == "presentation-imports-usecase-library" {
			caught = append(caught, v)
		}
	}
	if len(caught) != 1 {
		t.Fatalf("caught %d violation(s), want exactly the library import: %+v", len(caught), caught)
	}
	if caught[0].Path != "source/service/presentation/nkfile/cmd_up.go" {
		t.Errorf("caught %q", caught[0].Path)
	}
}

// TestCollect_FindsServiceSliceRules gives each rule of a service's shape one
// violating and one allowed case. They exist because the shape lived in prose
// and two workers ignored it (conversations L6).
func TestCollect_FindsServiceSliceRules(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	write(t, root, "source/services/talk/go.mod", "module naokiagents/services/talk\n\ngo 1.25.0\n")

	// service-root-implementation: violating — the root reaches its own
	// internal/ and the database.
	write(t, root, "source/services/talk/talk.go", `package talk
import (
	_ "database/sql"
	_ "naokiagents/services/talk/internal/store"
)`)
	// Allowed: a sibling implementation package may import both.
	write(t, root, "source/services/talk/postgres/postgres.go", `package postgres
import (
	_ "database/sql"
	_ "naokiagents/services/talk/internal/store"
)`)

	// execute-imports-io + service-slice-without-test: violating.
	write(t, root, "source/services/talk/internal/messages/append/execute.go", `package append
import _ "database/sql"`)
	// Allowed: a slice whose policy depends only on its port, with its test,
	// and its SQL in postgres.go.
	write(t, root, "source/services/talk/internal/messages/tail/execute.go", `package tail
import _ "context"`)
	write(t, root, "source/services/talk/internal/messages/tail/execute_test.go", `package tail`)
	write(t, root, "source/services/talk/internal/messages/tail/postgres.go", `package tail
import _ "database/sql"`)
	// Allowed: a query package has no execute.go and needs no slice test.
	write(t, root, "source/services/talk/internal/messages/query.go", `package messages
import _ "database/sql"`)

	got, err := Collect(root)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, v := range got {
		counts[v.Rule]++
	}
	want := map[string]int{
		"service-root-implementation": 2,
		"execute-imports-io":          1,
		"service-slice-without-test":  1,
	}
	for rule, n := range want {
		if counts[rule] != n {
			t.Errorf("rule %s: got %d, want %d (all: %v)", rule, counts[rule], n, got)
		}
	}
	for _, v := range got {
		if _, ok := want[v.Rule]; !ok {
			t.Errorf("unexpected violation: %v", v)
		}
	}
}
