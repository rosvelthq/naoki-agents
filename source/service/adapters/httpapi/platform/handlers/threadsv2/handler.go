// Package threadsv2 serves /v2/threads: one thread resource
// for every thread type, paged by position, exposing only the human view of
// each row (CONTRACT.md §13.2). Writes and the stream live elsewhere (L9b).
package threadsv2

import (
	"context"
	"net/http"

	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/conversations"
)

// Conversations is the slice of the conversations service these handlers
// read. The composition root hands the service in; nothing here writes.
type Conversations interface {
	GetThread(ctx context.Context, q conversations.GetThread) (conversations.Thread, error)
	ThreadState(ctx context.Context, q conversations.GetThread) (conversations.ThreadState, error)
	Tail(ctx context.Context, q conversations.Tail) ([]conversations.Message, error)
	List(ctx context.Context, q conversations.List) (conversations.Page, error)
	GetMessage(ctx context.Context, q conversations.GetMessage) (conversations.Message, error)
	Append(ctx context.Context, cmd conversations.Append) ([]conversations.Message, error)
}

// ClientVersionHeader names the client build. /v2 records it on every request
// (it is what will tell when /v1 can be switched off) and rejects nothing yet.
const ClientVersionHeader = "X-Client-Version"

// Accounts resolves the people who wrote in a thread. A member without the
// right to list the organization's members still sees who they talk to.
type Accounts interface {
	GetEmailsByAccountIDs(ctx context.Context, accountIDs []string) (map[string]string, error)
}

type Handler struct {
	conv     Conversations
	accounts Accounts
	log      output.Logger
}

// NewHandler takes the conversations service, the account lookup (nil leaves
// pages without authors) and the request logger. Request
// dependencies that are org-scoped (permissions, tickets, the chat owner
// check) come from the request scope.
func NewHandler(conv Conversations, accounts Accounts, logger output.Logger) *Handler {
	if conv == nil {
		panic("threadsv2: conversations is required")
	}
	if logger == nil {
		logger = output.Discard
	}
	return &Handler{conv: conv, accounts: accounts, log: logger}
}

func (h *Handler) logRequest(r *http.Request, route string) {
	h.log.Log(domainlog.NewInfo("v2 thread request", domainlog.Fields(
		"route", route,
		"threadId", r.PathValue("threadId"),
		"clientVersion", r.Header.Get(ClientVersionHeader),
	)))
}
