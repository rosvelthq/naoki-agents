package list

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/naokifile"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	Evaluations []naokifile.Evaluation
}
