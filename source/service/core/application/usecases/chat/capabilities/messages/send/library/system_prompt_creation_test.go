package library_test

import (
	"strings"
	"testing"

	sendlib "naokiagents/service/core/application/usecases/chat/capabilities/messages/send/library"
)

var allModes = []sendlib.Mode{sendlib.ModeFlexible, sendlib.ModeBuild, sendlib.ModePlan}

// The creation contract is shared by every mode. It must forbid the removed
// shortcut tools, name the single canonical full-product creator, and block the
// exact improvisations we saw: substituting a partial tool and claiming an
// inability to delete a mis-created project.
func TestPrompt_CreationContractIsDeterministicInEveryMode(t *testing.T) {
	for _, mode := range allModes {
		prompt := sendlib.CreationPromptForMode(mode)
		for _, want := range []string{
			"naoki_create_project_from_plan, and nothing else",
			"You do NOT have naoki_create_project_from_template or naoki_create_project_simple",
			"never fall back to a bare scaffold",
			"Empty project (no template, no agent, no skills, no ticket): naoki_create_project",
			"Ask only for the name",
			"Existing GitHub repository: naoki_create_project_from_repository",
			"never claim you \"cannot delete\" or lack access as a reason to improvise",
			"delete it with naoki_delete_project",
		} {
			if !strings.Contains(prompt, want) {
				t.Fatalf("mode %q creation contract missing %q", mode, want)
			}
		}
		// The dead shortcut tools must never be recommended.
		for _, forbidden := range []string{
			"naoki_choose_design_style_extended",
			"call naoki_create_project_simple",
			"call naoki_create_project_from_template",
		} {
			if strings.Contains(prompt, forbidden) {
				t.Fatalf("mode %q prompt must not reference removed tool usage %q", mode, forbidden)
			}
		}
	}
}

func TestBuildPrompt_SkipsInterviewAndAlwaysCreates(t *testing.T) {
	prompt := sendlib.CreationPromptForMode(sendlib.ModeBuild)
	for _, want := range []string{
		"Mode: BUILD (strict)",
		"Do NOT run a clarifying interview",
		"synthesize them from the request",
		"The turn always ends with the full package created",
		"exception is an explicit request for an empty project",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("build prompt missing %q", want)
		}
	}
}

// PLAN ends at the canvas: naoki_plan_backlog opens it, the user approves and
// creates from there. The prompt must not send the assistant past that point,
// and must not let it substitute a plan written as chat text for the tool call.
func TestPlanPrompt_InterviewsThenOpensPlanCanvas(t *testing.T) {
	prompt := sendlib.CreationPromptForMode(sendlib.ModePlan)
	for _, want := range []string{
		"Mode: PLAN (strict)",
		"ALWAYS end the turn by calling naoki_plan_backlog",
		"The plan canvas IS the deliverable",
		"do NOT create the project yourself",
		"instead of calling naoki_plan_backlog",
		"3 high-signal questions",
		"naoki_choose_design_style",
		"product surface",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("plan prompt missing %q", want)
		}
	}
	// The old contract sent PLAN straight to creation, which is why the canvas
	// never opened. It must not come back.
	for _, banned := range []string{
		"you do NOT stop at naoki_plan_backlog",
		"ALWAYS create the full package",
	} {
		if strings.Contains(prompt, banned) {
			t.Errorf("plan prompt still carries %q", banned)
		}
	}
}

func TestFlexiblePrompt_IsLooseButHonorsContract(t *testing.T) {
	prompt := sendlib.CreationPromptForMode(sendlib.ModeFlexible)
	for _, want := range []string{
		"Mode: FLEXIBLE (default)",
		"Prefer inferring over interrogating",
		"naoki_plan_backlog to hand the plan off for review",
		"not forced into their fixed sequence",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("flexible prompt missing %q", want)
		}
	}
}

func TestPrompt_IncludesUISupportedFormattingGuidance(t *testing.T) {
	for _, mode := range allModes {
		prompt := sendlib.CreationPromptForMode(mode)
		for _, want := range []string{
			"Formatting: write replies in Markdown",
			"Headings with #, ## or ###",
			"Tables with | cells |",
			"Avoid unsupported syntax such as blockquotes",
		} {
			if !strings.Contains(prompt, want) {
				t.Fatalf("prompt for mode %q missing %q", mode, want)
			}
		}
	}
}

func TestAllModePromptsPermitWebSearch(t *testing.T) {
	for _, mode := range allModes {
		prompt := sendlib.CreationPromptForMode(mode)
		if strings.Contains(prompt, "no web access") {
			t.Fatalf("prompt for mode %q must not deny web access", mode)
		}
	}
}

func TestPrompt_FramesUIHandoffsAsUserGuidance(t *testing.T) {
	prompt := sendlib.CreationPromptForMode(sendlib.ModePlan)
	for _, want := range []string{
		"Tool handoffs must feel like guidance",
		"Never tell the user",
		"let's launch the selector",
		"To move forward, choose",
		"Keep collecting the required information",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing UI handoff guidance %q", want)
		}
	}
}

func TestPrompt_MCPConnectionsAreProjectUsable(t *testing.T) {
	prompt := sendlib.CreationPromptForMode(sendlib.ModeFlexible)
	for _, want := range []string{
		"make sure it is project-usable",
		"set is_all_projects=true so it is available everywhere",
		"pass the connected server names to the create tool's mcp_server_names",
		"If the project already exists, call naoki_link_mcp_server for it instead",
		"Assistant-only MCP connections are not enough for later project agents and tasks",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing MCP project-sharing guidance %q", want)
		}
	}
}

func TestPrompt_MultiRepoProjectsRequireDistinctNaokiFilePorts(t *testing.T) {
	prompt := sendlib.CreationPromptForMode(sendlib.ModeFlexible)
	for _, want := range []string{
		"each repository must have its own distinct naoki file port",
		"Do not reuse the same naoki file port across repos",
		"If there are multiple repositories, the playbook must state that each one uses a distinct naoki file port",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing multi-repo naoki file port guidance %q", want)
		}
	}
}

func TestPrompt_StatesInfrastructureAndDeploymentLimits(t *testing.T) {
	prompt := sendlib.CreationPromptForMode(sendlib.ModeFlexible)
	for _, want := range []string{
		"cannot provision cloud infrastructure",
		"deploy apps to production",
		"Do not ask users how they want to deploy infrastructure",
		"Laravel/PHP",
		"Express/Node",
		"Supabase-first",
		"Other/no preference",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing infrastructure/deployment guidance %q", want)
		}
	}
	if strings.Contains(prompt, "How do you want to deploy") {
		t.Fatalf("prompt must not encourage deployment questions")
	}
}
