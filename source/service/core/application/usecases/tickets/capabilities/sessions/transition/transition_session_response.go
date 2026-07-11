package transition

import (
	"naokiagents/service/core/application/interfaces"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	ID        string
	Status    string
	Substatus string
}
