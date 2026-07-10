package library_test

import (
	"strings"
	"testing"

	sendlib "naokiagents/service/core/application/usecases/chat/capabilities/messages/send/library"
)

func TestAgentPrompt_SeparatesDirectProjectCreationFromPlanningInterview(t *testing.T) {
	prompt := sendlib.SystemPromptForMode(sendlib.ModeAgent)

	for _, want := range []string{
		"Creating a new project directly",
		"Always infer the project name from the user's request",
		"never ask for the name",
		"This is not the planning interview above.",
		"Ask only for missing information required to choose the correct creation tool",
		"Do not ask for deployment target, infrastructure provider, template approval, repository setup, or implementation details",
		"For backend/API requests, if runtime/framework is the missing decision",
		"where people will use it",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("agent prompt missing %q\n--- prompt ---\n%s", want, prompt)
		}
	}

	if strings.Contains(prompt, "What should we call the app?") {
		t.Fatalf("agent prompt must not ask for app names\n--- prompt ---\n%s", prompt)
	}
}

func TestPrompt_IncludesUISupportedFormattingGuidance(t *testing.T) {
	for _, mode := range []sendlib.Mode{sendlib.ModeAsk, sendlib.ModeWeb, sendlib.ModePlan, sendlib.ModeSimple, sendlib.ModeAgent} {
		prompt := sendlib.SystemPromptForMode(mode)
		for _, want := range []string{
			"Formatting: write replies in Markdown",
			"Headings with #, ## or ###",
			"Tables with | cells |",
			"Avoid unsupported syntax such as blockquotes",
		} {
			if !strings.Contains(prompt, want) {
				t.Fatalf("prompt for mode %q missing %q\n--- prompt ---\n%s", mode, want, prompt)
			}
		}
	}
}

func TestAllModePromptsPermitWebSearch(t *testing.T) {
	for _, mode := range []sendlib.Mode{sendlib.ModeAsk, sendlib.ModeWeb, sendlib.ModePlan, sendlib.ModeSimple, sendlib.ModeAgent} {
		prompt := sendlib.SystemPromptForMode(mode)
		if strings.Contains(prompt, "no web access") {
			t.Fatalf("prompt for mode %q must not deny web access\n--- prompt ---\n%s", mode, prompt)
		}
		if !strings.Contains(prompt, "web") {
			t.Fatalf("prompt for mode %q should mention web capability\n--- prompt ---\n%s", mode, prompt)
		}
	}
}

func TestPrompt_FramesUIHandoffsAsUserGuidance(t *testing.T) {
	prompt := sendlib.SystemPromptForMode(sendlib.ModePlan)
	for _, want := range []string{
		"Tool handoffs must feel like guidance",
		"Never tell the user",
		"let's launch the selector",
		"To move forward, choose",
		"Keep collecting the required information",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing UI handoff guidance %q\n--- prompt ---\n%s", want, prompt)
		}
	}
}

func TestPrompt_PreservesPlanFirstSequence(t *testing.T) {
	for _, mode := range []sendlib.Mode{sendlib.ModePlan, sendlib.ModeAgent} {
		prompt := sendlib.SystemPromptForMode(mode)
		for _, want := range []string{
			"Sequence discipline",
			"A selected visual style, successful MCP connection, or completed research panel is not approval to create a project",
			"the final action is naoki_plan_backlog",
			"Do not call naoki_create_project_from_plan in that sequence",
			"after they approve a presented plan and ask to proceed",
		} {
			if !strings.Contains(prompt, want) {
				t.Fatalf("prompt for mode %q missing plan-first sequencing guidance %q\n--- prompt ---\n%s", mode, want, prompt)
			}
		}
		if strings.Contains(prompt, "then naoki_plan_backlog or naoki_create_project_from_plan") {
			t.Fatalf("prompt for mode %q must not leave plan/create ambiguous\n--- prompt ---\n%s", mode, prompt)
		}
	}
}

func TestPrompt_MCPConnectionsAreProjectUsable(t *testing.T) {
	prompt := sendlib.SystemPromptForMode(sendlib.ModeAgent)
	for _, want := range []string{
		"make sure it is project-usable",
		"set is_all_projects=true so it is available everywhere",
		"pass the connected server names to the create tool's mcp_server_names",
		"If the project already exists, call naoki_link_mcp_server for it instead",
		"Assistant-only MCP connections are not enough for later project agents and tasks",
		"is_all_projects=true so future project tasks can use it",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("agent prompt missing MCP project-sharing guidance %q\n--- prompt ---\n%s", want, prompt)
		}
	}
}

func TestPrompt_MultiRepoProjectsRequireDistinctNaokiFilePorts(t *testing.T) {
	prompt := sendlib.SystemPromptForMode(sendlib.ModeAgent)
	for _, want := range []string{
		"each repository must have its own distinct naoki file port",
		"Do not reuse the same naoki file port across repos",
		"If there are multiple repositories, the playbook must state that each one uses a distinct naoki file port",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("agent prompt missing multi-repo naoki file port guidance %q\n--- prompt ---\n%s", want, prompt)
		}
	}
}

func TestPrompt_StatesInfrastructureAndDeploymentLimits(t *testing.T) {
	prompt := sendlib.SystemPromptForMode(sendlib.ModeAgent)

	for _, want := range []string{
		"Naoki/Rosvelt can create projects, tickets, agents, skills, repository scaffolds, and backend or web app code from templates",
		"cannot provision cloud infrastructure",
		"deploy apps to production",
		"Do not ask users how they want to deploy infrastructure",
		"Laravel/PHP",
		"Express/Node",
		"Supabase-first",
		"Other/no preference",
		"search templates and create from the best match",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing infrastructure/deployment guidance %q\n--- prompt ---\n%s", want, prompt)
		}
	}

	for _, avoid := range []string{
		"architecture/infrastructure decision",
		"How do you want to deploy",
	} {
		if strings.Contains(prompt, avoid) {
			t.Fatalf("prompt must not encourage deployment/infrastructure questions; found %q\n--- prompt ---\n%s", avoid, prompt)
		}
	}
}

func TestPlanPrompt_PrefersFewUserFriendlyClarifications(t *testing.T) {
	prompt := sendlib.SystemPromptForMode(sendlib.ModePlan)

	for _, want := range []string{
		"Prefer exactly 3 high-signal questions",
		"Ask about product surface, not deployment target",
		"Browser",
		"Phone",
		"Question style is strict: ask one clear, user-friendly question only",
		"naoki_choose_design_style",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("plan prompt missing %q\n--- prompt ---\n%s", want, prompt)
		}
	}

	if strings.Contains(prompt, "Include stack/framework names") {
		t.Fatalf("plan prompt must not suggest asking for stack/framework names\n--- prompt ---\n%s", prompt)
	}
}
