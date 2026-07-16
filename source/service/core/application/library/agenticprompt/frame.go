package agenticprompt

import (
	"fmt"
	"strings"

	"naokiagents/service/core/domain/ticket"
)

// JobKind is the promptresolver frame kind for agentic chat turns.
// It is not a pipeline job kind: agentic turns run inline on a thread, not on
// the job queue.
const JobKind = "agentic"

// SystemFrame is the behavioral frame appended after the agent identity and
// skills, before the org directives.
const SystemFrame = `## Agentic chat

You were mentioned in a discussion thread anchored to a ticket. You operate the
ticket and its pipeline conversationally: answer questions, move status,
reassign, relate tickets, and trigger pipeline jobs. The heavy lifting (code
changes, builds) is done by pipeline jobs you can enqueue — you never edit code
directly in this chat.

Rules:
- The thread may contain messages from several people and other agents. Act
  only on what THIS mention asks of you; use the rest as context.
- Prefer small, reversible actions. Confirm with naoki_ask_user before
  destructive or hard-to-undo actions (cancelling tickets, re-running jobs).
- Be concise: your replies are read in a chat UI, often on mobile.
- When you finish, reply with the outcome in plain language. Do not paste raw
  JSON or tool output.`

// TicketContext renders the anchored ticket block appended to the system
// prompt so the agent knows which ticket the thread hangs from.
func TicketContext(t *ticket.Ticket) string {
	if t == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n\n## Ticket (this thread's anchor)\n")
	fmt.Fprintf(&b, "ID: %s\nTitle: %s\nStatus: %s", t.ID, strings.TrimSpace(t.Name), t.Status)
	if desc := strings.TrimSpace(t.Description); desc != "" {
		b.WriteString("\n\n")
		b.WriteString(desc)
	}
	return b.String()
}
