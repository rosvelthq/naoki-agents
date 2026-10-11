package reject

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/naokifile"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	Revision naokifile.Revision
}
