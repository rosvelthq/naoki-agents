package ticket

import "errors"

// Agentic chat (mention-triggered agent turns on STANDARD ticket threads).
// Distinct from the Agentic pipeline tag in agentic.go.
var (
	ErrAgenticNotStandard      = errors.New("agentic chat requires a STANDARD ticket")
	ErrNoAgentMention          = errors.New("message does not mention an agent")
	ErrMentionedAgentNotFound  = errors.New("mentioned agent not found or not active")
	ErrMentionedAgentAmbiguous = errors.New("mentioned agent name matches more than one agent")
	ErrInvalidAgenticSend      = errors.New("invalid agentic send")
	ErrAgenticBusy             = errors.New("agentic turn in progress on this thread")
	ErrAgenticAwaitingUser     = errors.New("agent is waiting for an ask_user answer on this thread")
	ErrNoPendingAskUser        = errors.New("no pending naoki_ask_user tool call to answer")
)
