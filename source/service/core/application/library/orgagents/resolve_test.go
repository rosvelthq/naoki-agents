package orgagents

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/domain/agent"
	"naokiagents/service/core/domain/organization"
)

type stubOrgAgents struct {
	agents []organization.Agent
	err    error
}

func (s stubOrgAgents) Create(context.Context, organization.Agent) (string, error) {
	panic("unused")
}
func (s stubOrgAgents) GetByID(context.Context, string) (*organization.Agent, error) {
	panic("unused")
}
func (s stubOrgAgents) ListByOrganization(context.Context) ([]organization.Agent, error) {
	return s.agents, s.err
}
func (s stubOrgAgents) Update(context.Context, organization.Agent) error { panic("unused") }
func (s stubOrgAgents) Delete(context.Context, string) error             { panic("unused") }
func (s stubOrgAgents) LinkSkill(context.Context, string, string) error  { panic("unused") }
func (s stubOrgAgents) UnlinkSkill(context.Context, string, string) error {
	panic("unused")
}
func (s stubOrgAgents) ListSkillIDs(context.Context, string) ([]string, error) {
	panic("unused")
}

func TestResolveAssignmentID_PassthroughOrgAgent(t *testing.T) {
	got, err := ResolveAssignmentID(context.Background(), stubOrgAgents{}, "org-agent-1")
	if err != nil || got != "org-agent-1" {
		t.Fatalf("got=%q err=%v", got, err)
	}
}

func TestResolveAssignmentID_MapsCanonicalFullstack(t *testing.T) {
	repo := stubOrgAgents{agents: []organization.Agent{{
		ID: "01a01d32-bf1f-7d2f-9952-7cc4041422a9", Name: agent.FullstackAgentName,
		Status: organization.AgentStatusActive,
	}}}
	got, err := ResolveAssignmentID(context.Background(), repo, agent.FullstackAgentID)
	if err != nil || got != "01a01d32-bf1f-7d2f-9952-7cc4041422a9" {
		t.Fatalf("got=%q err=%v", got, err)
	}
}

func TestResolveAssignmentID_MissingDefaultAgent(t *testing.T) {
	_, err := ResolveAssignmentID(context.Background(), stubOrgAgents{}, agent.FullstackAgentID)
	if !errors.Is(err, organization.ErrAgentNotFound) {
		t.Fatalf("err=%v", err)
	}
}
