package upsert

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResult
	Name      string
	Reference string
}
