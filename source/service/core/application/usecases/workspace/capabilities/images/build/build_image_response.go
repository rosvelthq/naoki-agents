package build

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type Response struct {
	interfaces.UseCaseBaseResponse

	Digest      output.Digest
	ImageRef    string
	Fingerprint string
	Cached      bool
}
