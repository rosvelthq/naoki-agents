package create

import (
	"context"
	"fmt"
	"strings"

	linkskill "naokiagents/service/core/application/usecases/organizations/resources/agents/linkskill"
	createskill "naokiagents/service/core/application/usecases/organizations/resources/skills/create"
	"naokiagents/service/core/domain/backlog"
)

type specializedSkillSpec struct {
	suffix      string
	description string
	content     string
}

func (uc *UseCase) createSpecializedSkills(ctx context.Context, agentID string, cmd Command) ([]SkillRef, error) {
	specs := buildSpecializedSkillSpecs(cmd)
	created := make([]SkillRef, 0, len(specs))
	for _, spec := range specs {
		resp, err := uc.createSkill.Execute(ctx, createskill.Command{
			Name:        buildSpecializedSkillName(cmd.Name, spec.suffix),
			Description: spec.description,
			Content:     spec.content,
		})
		if err != nil {
			return nil, fmt.Errorf("create %s skill: %w", strings.ToLower(spec.suffix), err)
		}
		if _, err := uc.linkSkill.Execute(ctx, linkskill.Command{
			AgentID: agentID,
			SkillID: resp.Skill.ID,
		}); err != nil {
			return nil, fmt.Errorf("link %s skill to agent: %w", strings.ToLower(spec.suffix), err)
		}
		created = append(created, SkillRef{ID: resp.Skill.ID, Name: resp.Skill.Name})
	}
	return created, nil
}

func buildSpecializedSkillName(appName, suffix string) string {
	appName = strings.TrimSpace(appName)
	if appName == "" {
		return suffix
	}
	return fmt.Sprintf("%s - %s", appName, suffix)
}

func buildSpecializedSkillSpecs(cmd Command) []specializedSkillSpec {
	ctx := projectSkillContext(cmd)
	return []specializedSkillSpec{
		{
			suffix:      "Requirements Skill",
			description: fmt.Sprintf("Requirements and acceptance rules for %s.", cmd.Name),
			content: specializedSkillContent("Requirements Skill", ctx, []string{
				"Treat user-confirmed answers as source-of-truth requirements.",
				"Preserve explicit non-goals and do not expand scope without a new user decision.",
				"Translate every product rule into concrete acceptance criteria before implementation.",
				"Flag ambiguity when business logic, roles, permissions, or success criteria conflict.",
			}),
		},
		{
			suffix:      "Product Skill",
			description: fmt.Sprintf("Product strategy, v1 scope, and workflow rules for %s.", cmd.Name),
			content: specializedSkillContent("Product Skill", ctx, []string{
				"Prioritize the smallest complete v1 that delivers the user's core outcome.",
				"Keep backlog order aligned with user value and implementation dependencies.",
				"Make primary workflows complete, including empty, loading, error, and recovery states.",
				"Use metrics, roles, and lifecycle decisions from clarifications when present.",
			}),
		},
		{
			suffix:      "Design Skill",
			description: fmt.Sprintf("UX, interaction, and visual design rules for %s.", cmd.Name),
			content: appendDesignStyleSection(specializedSkillContent("Design Skill", ctx, []string{
				"Honor the confirmed design style, platform priority, and primary workflow.",
				"Design real product screens, not generic starter pages or placeholder marketing.",
				"Keep navigation, hierarchy, accessibility, responsive behavior, and state design coherent.",
				"For API/backend products, treat this as developer experience design: endpoints, docs, errors, and onboarding.",
			}), cmd),
		},
		{
			suffix:      "Data Skill",
			description: fmt.Sprintf("Data model, ownership, lifecycle, and integration rules for %s.", cmd.Name),
			content: specializedSkillContent("Data Skill", ctx, []string{
				"Derive entities, ownership, relationships, and lifecycle states from the plan.",
				"Handle privacy, retention, import/export, analytics, and migrations when the product requires them.",
				"Keep schemas and API contracts aligned with business rules and user stories.",
				"Do not invent third-party data flows or persistence requirements beyond the user's scope.",
			}),
		},
		{
			suffix:      "Testing Skill",
			description: fmt.Sprintf("Testing, acceptance, and release-readiness rules for %s.", cmd.Name),
			content: specializedSkillContent("Testing Skill", ctx, []string{
				"Test the critical user flows and risky integration boundaries first.",
				"Use acceptance criteria from requirements and user stories as the test oracle.",
				"Cover auth, permissions, data mutations, error states, and launch gates when applicable.",
				"Keep tests proportionate to risk; do not block the first build with unrelated coverage goals.",
			}),
		},
	}
}

func projectSkillContext(cmd Command) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Project: %s\n", strings.TrimSpace(cmd.Name)))
	if desc := strings.TrimSpace(cmd.Description); desc != "" {
		sb.WriteString(fmt.Sprintf("Description: %s\n", desc))
	}
	if pt := strings.TrimSpace(string(cmd.Backlog.ProductType)); pt != "" {
		sb.WriteString(fmt.Sprintf("Product type: %s\n", pt))
	}
	if techs := collectTechStack(cmd.Backlog); len(techs) > 0 {
		sb.WriteString(fmt.Sprintf("Tech stack: %s\n", strings.Join(techs, " · ")))
	}
	if decisions := renderClarifications(cmd.Clarifications); decisions != "" {
		sb.WriteString("\nConfirmed decisions:\n")
		sb.WriteString(decisions)
		sb.WriteString("\n")
	}
	if summary := renderPlanSummary(cmd.Backlog); summary != "" {
		sb.WriteString("\nPlan summary:\n")
		sb.WriteString(summary)
	}
	return strings.TrimSpace(sb.String())
}

func specializedSkillContent(title, context string, rules []string) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("# %s\n\n", title))
	sb.WriteString("Use this skill when planning, evaluating, or implementing the project. It is project-specific and must be applied together with the build playbook.\n\n")
	if context != "" {
		sb.WriteString("## Project context\n\n")
		sb.WriteString(context)
		sb.WriteString("\n\n")
	}
	sb.WriteString("## Rules\n")
	for _, rule := range rules {
		sb.WriteString(fmt.Sprintf("- %s\n", rule))
	}
	return strings.TrimSpace(sb.String())
}

func renderPlanSummary(b backlog.Backlog) string {
	var sb strings.Builder
	writeSectionSummary := func(label string, names []string) {
		if len(names) == 0 {
			return
		}
		sb.WriteString(fmt.Sprintf("%s: %s\n", label, strings.Join(names, "; ")))
	}
	writeSectionSummary("Backlog sections", backlogSectionNames(b))
	writeSectionSummary("Story groups", storySectionNames(b))
	writeSectionSummary("Route/screen groups", routeSectionNames(b))
	return strings.TrimSpace(sb.String())
}

func backlogSectionNames(b backlog.Backlog) []string {
	out := make([]string, 0, len(b.Sections))
	for _, s := range b.Sections {
		if name := strings.TrimSpace(s.Title); name != "" {
			out = append(out, name)
		}
	}
	return out
}

func storySectionNames(b backlog.Backlog) []string {
	out := make([]string, 0, len(b.Stories))
	for _, s := range b.Stories {
		if name := strings.TrimSpace(s.Title); name != "" {
			out = append(out, name)
		}
	}
	return out
}

func routeSectionNames(b backlog.Backlog) []string {
	out := make([]string, 0, len(b.Routes))
	for _, s := range b.Routes {
		if name := strings.TrimSpace(s.Title); name != "" {
			out = append(out, name)
		}
	}
	return out
}
