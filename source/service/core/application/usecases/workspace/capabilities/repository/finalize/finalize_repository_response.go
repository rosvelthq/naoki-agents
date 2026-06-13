package finalize

import (
	"naokiagents/service/core/application/interfaces"
)

// Response is the human note returned to the job log.
type Response struct {
	interfaces.UseCaseBaseResponse

	Note string
}
