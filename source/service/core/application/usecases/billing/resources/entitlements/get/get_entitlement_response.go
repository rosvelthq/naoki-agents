package get

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResponse
	Snapshot interfaces.EntitlementsSnapshot
}
