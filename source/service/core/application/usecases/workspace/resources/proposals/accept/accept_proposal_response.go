package accept

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResponse
	Snapshot interfaces.NaokifileSnapshot
}
