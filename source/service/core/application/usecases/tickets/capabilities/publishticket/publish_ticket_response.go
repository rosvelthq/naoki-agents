package publishticket

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResponse
	TicketID               string
	MergedPRs              []int
	MovedToDone            bool
	EnqueuedActionRunJobID string
	// SyncQueued is set when MergePR was blocked and GIT_SYNC_BASE was
	// enqueued with publish_after (HTTP 202). MergedPRs stays empty.
	SyncQueued bool
	SyncJobID  string
}
