package apply

import (
	"naokiagents/service/core/application/interfaces"
	execpayload "naokiagents/service/core/application/library/ticketeventappend/executed"
	"naokiagents/service/core/domain/ticketexecution"
)

type RecordCommand struct {
	interfaces.UseCaseBaseCommand
	JobID          string
	Attempt        ticketexecution.Attempt
	FinalMessage   string
	PullRequests   []execpayload.PullRequestRef
}
