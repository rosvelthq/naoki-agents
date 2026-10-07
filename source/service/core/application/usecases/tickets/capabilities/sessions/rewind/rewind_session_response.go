package rewind

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResponse
	// ThreadID is the new chat thread, already the session's conversation.
	ThreadID           string
	ForkedFromThreadID string
	ForkedAtPosition   int64
	// CodeRestored reports whether the workspace now holds RestoredSHA's
	// files. When false, CodeNote says why; the conversation was rewound
	// either way.
	CodeRestored bool
	RestoredSHA  string
	CodeNote     string
	// DraftText is the undone message's text, for the composer.
	DraftText string
}
