package wire

import (
	yamlparser "naokiagents/service/adapters/naokifileparser/yaml"
	"naokiagents/service/core/ports/output"
)

// state carries intermediate wiring values from wireInfra to wireVCS and wireWorkers.
type state struct {
	logger       output.Logger
	txMgr        output.TxManager
	jobQueueAll  output.JobQueue
	parser       yamlparser.Parser
	imgBuilder   output.ImageBuilder
	emailSender  output.EmailSender
	vcsAppClient output.VCSAppClient
}
