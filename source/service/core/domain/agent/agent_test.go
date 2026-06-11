package agent_test

import (
	"testing"

	"naokiagents/service/core/domain/agent"
)

func TestIsBuiltin_AllKnownIDs(t *testing.T) {
	ids := []string{
		agent.FullstackAgentID,
		agent.FrontendAgentID,
		agent.BackendAgentID,
		agent.DesignerAgentID,
		agent.ReactNativeAgentID,
		agent.SwiftAgentID,
		agent.SupabaseAgentID,
		agent.BugSolverAgentID,
		agent.NPMSolverAgentID,
	}
	for _, id := range ids {
		id := id
		t.Run(id, func(t *testing.T) {
			if !agent.IsBuiltin(&id) {
				t.Errorf("IsBuiltin(%q) = false, want true", id)
			}
		})
	}
}

func TestIsBuiltin_UnknownID(t *testing.T) {
	unknown := "00000000-0000-4000-8000-000000000bad"
	if agent.IsBuiltin(&unknown) {
		t.Errorf("IsBuiltin(%q) = true, want false", unknown)
	}
}

func TestIsBuiltin_Nil(t *testing.T) {
	if agent.IsBuiltin(nil) {
		t.Error("IsBuiltin(nil) = true, want false")
	}
}

func TestAgentSkills_AllBuiltinsHaveSkills(t *testing.T) {
	ids := []string{
		agent.FullstackAgentID,
		agent.FrontendAgentID,
		agent.BackendAgentID,
		agent.DesignerAgentID,
		agent.ReactNativeAgentID,
		agent.SwiftAgentID,
		agent.SupabaseAgentID,
		agent.BugSolverAgentID,
		agent.NPMSolverAgentID,
	}
	for _, id := range ids {
		skills, ok := agent.AgentSkills[id]
		if !ok || len(skills) == 0 {
			t.Errorf("AgentSkills[%q]: missing or empty", id)
		}
	}
}
