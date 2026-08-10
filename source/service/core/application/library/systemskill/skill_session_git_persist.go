package systemskill

import (
	"strings"

	gitcommit "naokiagents/service/core/application/library/tools/namespaces/git/gitcommit"
	gitdiff "naokiagents/service/core/application/library/tools/namespaces/git/gitdiff"
	gitstatus "naokiagents/service/core/application/library/tools/namespaces/git/gitstatus"
	donetool "naokiagents/service/core/application/library/tools/namespaces/virtual/done"
)

// sessionGitPersist teaches interactive sessions that judged persist runs at
// turn end (sub-agent × workspace), not as the principal's happy-path tool.
func sessionGitPersist() Skill {
	return Skill{
		Slug:        "session-git-persist",
		Name:        "Session git persist",
		Description: "How session workspace changes reach the remote exec branch.",
		Tools:       []string{donetool.Name},
		JobKinds:    []string{"SESSION"},
		Mentions:    []string{gitstatus.Name, gitdiff.Name, gitcommit.Name},
		Render:      renderSessionGitPersist,
	}
}

func renderSessionGitPersist(c Ctx) string {
	var b strings.Builder
	b.WriteString(`The workspace is ephemeral. Unpushed edits disappear when the environment stops.

After you edit files across one or more workspaces, finish the turn normally`)
	if c.HasTools(donetool.Name) {
		b.WriteString(` (including ` + "`" + donetool.Name + "`" + ` when you are done with the user-facing work)`)
	}
	b.WriteString(`. The platform then runs a focused persist agent **once per active workspace** to judge commit / ignore / reject and push safe changes. Do not assume a blind auto-add of the whole tree.

You may still use git_status / git_diff / git_commit for local inspection or intentional local commits. Do not claim work is on the remote until persist has succeeded (or the user was told about a reject). Secrets must never be committed; prefer stopping over dumping credentials.

Never force-push main/master yourself; use the session/exec branch.`)
	return b.String()
}
