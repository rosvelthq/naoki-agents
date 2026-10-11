package validate

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	Content       []byte
	BaseCommitSHA string
}
