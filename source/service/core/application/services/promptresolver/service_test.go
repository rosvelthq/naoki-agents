package promptresolver_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"naokiagents/service/core/application/services/promptresolver"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/domain/ticket"
)

func TestResolveSystem_IncludesAgentSkillsAndMatchingDirective(t *testing.T) {
	agentID := "00000000-0000-4000-8000-00000000000a"
	skillID := "00000000-0000-4000-8000-00000000000b"
	orgID := "00000000-0000-4000-8000-00000000000c"

	agents := &testutil.MockOrgAgentRepository{
		GetByIDFn: func(_ context.Context, _, id string) (*organization.Agent, error) {
			return &organization.Agent{
				ID: id, OrganizationID: orgID, Name: "Naoki", Description: "bot",
				Status: organization.AgentStatusActive,
			}, nil
		},
		ListSkillIDsFn: func(_ context.Context, _ string) ([]string, error) {
			return []string{skillID}, nil
		},
	}
	skills := &testutil.MockOrgSkillRepository{
		GetByIDFn: func(_ context.Context, _, id string) (*organization.Skill, error) {
			return &organization.Skill{ID: id, Name: "lint", Content: "run tests"}, nil
		},
	}
	directives := &testutil.MockOrgDirectiveRepository{
		ListByOrganizationFn: func(_ context.Context, _ string) ([]organization.Directive, error) {
			now := time.Now()
			return []organization.Directive{
				{
					OrganizationID: orgID, Kind: organization.DirectiveRule,
					Name: "eval-rule", Content: "be careful",
					Rel: organization.DirectiveRel{JobKinds: []string{string(job.KindEvaluation)}},
					CreatedAt: now, UpdatedAt: now,
				},
				{
					OrganizationID: orgID, Kind: organization.DirectiveRule,
					Name: "exec-only", Content: "skip-me",
					Rel: organization.DirectiveRel{JobKinds: []string{string(job.KindExecution)}},
					CreatedAt: now, UpdatedAt: now,
				},
			}, nil
		},
	}

	svc := promptresolver.NewService(agents, skills, directives)
	out, err := svc.ResolveSystem(context.Background(), promptresolver.Input{
		OrganizationID: orgID,
		AgentID:        agentID,
		JobKind:        string(job.KindEvaluation),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(out, "Naoki") || !strings.Contains(out, "lint") || !strings.Contains(out, "be careful") {
		t.Fatalf("prompt missing expected sections: %q", out)
	}
	if !strings.Contains(out, "You are Naoki, an agent evaluating") {
		t.Fatalf("evaluation system frame missing: %q", out)
	}
	if strings.Contains(out, "skip-me") {
		t.Fatalf("non-matching directive leaked into prompt: %q", out)
	}
}

func TestResolveSystem_DisabledAgentRejected(t *testing.T) {
	agentID := "00000000-0000-4000-8000-00000000000a"
	agents := &testutil.MockOrgAgentRepository{
		GetByIDFn: func(_ context.Context, _, _ string) (*organization.Agent, error) {
			return &organization.Agent{Status: organization.AgentStatusDisabled}, nil
		},
	}
	svc := promptresolver.NewService(agents, &testutil.MockOrgSkillRepository{}, &testutil.MockOrgDirectiveRepository{})
	_, err := svc.ResolveSystem(context.Background(), promptresolver.Input{
		OrganizationID: "org-1",
		AgentID:        agentID,
		JobKind:        string(job.KindEvaluation),
	})
	if err == nil || !strings.Contains(err.Error(), organization.ErrAgentNotActive.Error()) {
		t.Fatalf("expected inactive agent error, got %v", err)
	}
}

func TestResolveSystem_ExecutionPurposeUsesGoFrames(t *testing.T) {
	agentID := "00000000-0000-4000-8000-00000000000a"
	orgID := "00000000-0000-4000-8000-00000000000c"

	agents := &testutil.MockOrgAgentRepository{
		GetByIDFn: func(_ context.Context, _, _ string) (*organization.Agent, error) {
			return &organization.Agent{Name: "Naoki", Status: organization.AgentStatusActive}, nil
		},
		ListSkillIDsFn: func(_ context.Context, _ string) ([]string, error) { return nil, nil },
	}
	svc := promptresolver.NewService(agents, &testutil.MockOrgSkillRepository{}, &testutil.MockOrgDirectiveRepository{})

	implTicket := &ticket.Ticket{Purpose: ticket.PurposeImplementation}
	out, err := svc.ResolveSystem(context.Background(), promptresolver.Input{
		OrganizationID: orgID, AgentID: agentID, JobKind: string(job.KindExecution), Ticket: implTicket,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "## Committing") || strings.Contains(out, "## Investigation only") {
		t.Fatalf("implementation prompt wrong: %q", out)
	}

	invTicket := &ticket.Ticket{Purpose: ticket.PurposeInvestigation}
	out, err = svc.ResolveSystem(context.Background(), promptresolver.Input{
		OrganizationID: orgID, AgentID: agentID, JobKind: string(job.KindExecution), Ticket: invTicket,
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "## Committing") || !strings.Contains(out, "## Investigation only") {
		t.Fatalf("investigation prompt wrong: %q", out)
	}
}

func TestResolveSystem_SkipsLegacySeededDirectives(t *testing.T) {
	agentID := "00000000-0000-4000-8000-00000000000a"
	orgID := "00000000-0000-4000-8000-00000000000c"
	now := time.Now()

	agents := &testutil.MockOrgAgentRepository{
		GetByIDFn: func(_ context.Context, _, _ string) (*organization.Agent, error) {
			return &organization.Agent{Name: "Naoki", Status: organization.AgentStatusActive}, nil
		},
		ListSkillIDsFn: func(_ context.Context, _ string) ([]string, error) { return nil, nil },
	}
	directives := &testutil.MockOrgDirectiveRepository{
		ListByOrganizationFn: func(_ context.Context, _ string) ([]organization.Directive, error) {
			return []organization.Directive{
				{
					OrganizationID: orgID, Kind: organization.DirectiveWorkflow,
					Name: organization.DefaultDirectiveNameEvalSystem, Content: "DUPLICATE-EVAL-FRAME",
					Rel: organization.DirectiveRel{JobKinds: []string{string(job.KindEvaluation)}},
					CreatedAt: now, UpdatedAt: now,
				},
				{
					OrganizationID: orgID, Kind: organization.DirectiveWorkflow,
					Name: organization.DefaultDirectiveNameExecFrame, Content: "DUPLICATE-EXEC-FRAME",
					Rel: organization.DirectiveRel{JobKinds: []string{string(job.KindExecution)}},
					CreatedAt: now, UpdatedAt: now,
				},
				{
					OrganizationID: orgID, Kind: organization.DirectiveGuide,
					Name: organization.DefaultDirectiveNameExecImplementationCommit, Content: "DUPLICATE-COMMIT",
					Rel: organization.DirectiveRel{JobKinds: []string{string(job.KindExecution)}},
					CreatedAt: now, UpdatedAt: now,
				},
			}, nil
		},
	}
	svc := promptresolver.NewService(agents, &testutil.MockOrgSkillRepository{}, directives)

	out, err := svc.ResolveSystem(context.Background(), promptresolver.Input{
		OrganizationID: orgID,
		AgentID:        agentID,
		JobKind:        string(job.KindExecution),
		Ticket:         &ticket.Ticket{Purpose: ticket.PurposeImplementation},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, dup := range []string{"DUPLICATE-EVAL-FRAME", "DUPLICATE-EXEC-FRAME", "DUPLICATE-COMMIT"} {
		if strings.Contains(out, dup) {
			t.Fatalf("legacy seeded directive leaked: %q in %q", dup, out)
		}
	}
	if !strings.Contains(out, "autonomous coding agent") {
		t.Fatalf("code frame missing: %q", out)
	}
}

func TestResolveSystem_OrgUIDirective_AppendedAfterCodeFrames(t *testing.T) {
	agentID := "00000000-0000-4000-8000-00000000000a"
	orgID := "00000000-0000-4000-8000-00000000000c"
	now := time.Now()

	agents := &testutil.MockOrgAgentRepository{
		GetByIDFn: func(_ context.Context, _, _ string) (*organization.Agent, error) {
			return &organization.Agent{Name: "Naoki", Status: organization.AgentStatusActive}, nil
		},
		ListSkillIDsFn: func(_ context.Context, _ string) ([]string, error) { return nil, nil },
	}
	directives := &testutil.MockOrgDirectiveRepository{
		ListByOrganizationFn: func(_ context.Context, _ string) ([]organization.Directive, error) {
			return []organization.Directive{{
				OrganizationID: orgID,
				Kind:           organization.DirectiveGuide,
				Name:           "pr73-execution-ui-quality",
				Content:        "Verify the styling toolchain uses Tailwind v4 before implementing UI.",
				Rel:            organization.DirectiveRel{JobKinds: []string{string(job.KindExecution)}},
				CreatedAt:      now,
				UpdatedAt:      now,
			}}, nil
		},
	}
	svc := promptresolver.NewService(agents, &testutil.MockOrgSkillRepository{}, directives)

	out, err := svc.ResolveSystem(context.Background(), promptresolver.Input{
		OrganizationID: orgID,
		AgentID:        agentID,
		JobKind:        string(job.KindExecution),
		Ticket:         &ticket.Ticket{Purpose: ticket.PurposeImplementation},
	})
	if err != nil {
		t.Fatal(err)
	}
	frameIdx := strings.Index(out, "autonomous coding agent")
	dirIdx := strings.Index(out, "styling toolchain")
	if frameIdx < 0 || dirIdx < 0 || dirIdx < frameIdx {
		t.Fatalf("expected code frame before org UI directive: %q", out)
	}
	if !strings.Contains(out, "Work discipline") {
		t.Fatalf("generic discipline missing from code frame: %q", out)
	}
}
