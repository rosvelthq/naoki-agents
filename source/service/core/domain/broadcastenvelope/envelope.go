// Package broadcastenvelope defines the wire shape of a realtime broadcast.
package broadcastenvelope

import "encoding/json"

const (
	KindTicketJobClaimed      = "TICKET_JOB_CLAIMED"
	KindTicketJobUpdate       = "TICKET_JOB_UPDATE"
	KindTicketJobFinished     = "TICKET_JOB_FINISHED"
	KindRepositoryLinkCreated = "REPOSITORY_LINK_CREATED"
	KindRepositoryLinkDeleted = "REPOSITORY_LINK_DELETED"
	KindTicketCreated         = "TICKET_CREATED"
	KindTicketDeleted         = "TICKET_DELETED"
	KindTicketStatusChanged   = "TICKET_STATUS_CHANGED"
	KindTicketRelationChanged = "TICKET_RELATION_CHANGED"
	KindTicketMemberChanged   = "TICKET_MEMBER_CHANGED"
	KindMessageUpsert         = "MESSAGE_UPSERT"
	KindCommentPinUpsert      = "COMMENT_PIN_UPSERT"
	KindTicketEventAppended   = "TICKET_EVENT_APPENDED"
	KindProjectJobClaimed     = "PROJECT_JOB_CLAIMED"
	KindProjectJobUpdate      = "PROJECT_JOB_UPDATE"
	KindProjectJobFinished    = "PROJECT_JOB_FINISHED"
	KindEnvironmentChanged    = "ENVIRONMENT_CHANGED"
	KindProjectSetupChanged   = "PROJECT_SETUP_CHANGED"
)

// Envelope is the JSON object sent as the Realtime broadcast body (Supabase "payload").
type Envelope struct {
	Channels []string        `json:"channels"`
	ID       string          `json:"id"`
	Kind     string          `json:"kind"`
	Data     json.RawMessage `json:"data"`
}
