package ticket

import "naokiagents/service/core/domain/thread"

// Thread types live in domain/thread (module thr_). Aliases keep existing
// call sites compiling during the cut (D-THR-03).

type ThreadType = thread.Type

const (
	ThreadDiscussion = thread.TypeDiscussion
	ThreadSystem     = thread.TypeSystem
	ThreadChat       = thread.TypeChat
	ThreadAssistant  = thread.TypeAssistant
)

type Thread = thread.Thread

type Author = thread.Author

const (
	AuthorUser   = thread.AuthorUser
	AuthorAgent  = thread.AuthorAgent
	AuthorSystem = thread.AuthorSystem
)

type Significance = thread.Significance

const (
	SignificanceTurn = thread.SignificanceTurn
	SignificanceLoop = thread.SignificanceLoop
)

type MessageKind = thread.MessageKind

const (
	MessageKindProse      = thread.MessageKindProse
	MessageKindAssistant  = thread.MessageKindAssistant
	MessageKindToolResult = thread.MessageKindToolResult
)

type MessageToolCall = thread.MessageToolCall
type Message = thread.Message
