package sessionagent

import (
	"naokiagents/service/core/application/library/systemskill"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
)

// SessionJobKind labels interactive turns for skill matching. Sessions run
// inline on a thread, not on the job queue, so this is not a job.Kind.
const SessionJobKind = "SESSION"

// withSystemSkills appends the built-in skills to the session's system message.
//
// It is done here, from the tool list that was just assembled, rather than where
// the prompt is otherwise built: the two would drift, and a skill describing
// tools the turn does not have is the exact failure this mechanism exists to
// prevent.
func withSystemSkills(history []output.LLMMessage, tools []agentloopsvc.Tool, projectID string) agentloopsvc.Conversation {
	names := make([]string, 0, len(tools))
	for _, t := range tools {
		names = append(names, t.Schema().Name)
	}
	section := systemskill.Render(systemskill.NewCtx(SessionJobKind, projectID, names))
	if section == "" {
		return agentloopsvc.Conversation(history)
	}

	out := make([]output.LLMMessage, len(history))
	copy(out, history)
	for i, msg := range out {
		if msg.Role == output.LLMRoleSystem {
			out[i].Content = msg.Content + "\n" + section
			return agentloopsvc.Conversation(out)
		}
	}
	// No system message to extend: prepend one rather than dropping the skills.
	return agentloopsvc.Conversation(append(
		[]output.LLMMessage{{Role: output.LLMRoleSystem, Content: section}}, out...))
}
