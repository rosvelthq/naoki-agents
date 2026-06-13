package commit

import (
	"naokiagents/service/core/application/interfaces"
)

// Response is the job note after a successful build (+ optional smoke).
type Response struct {
	interfaces.UseCaseBaseResponse

	Note string
}
