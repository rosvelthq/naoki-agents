package accept

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	interfaces.NaokifileProposalDecisionRequest
}
