package validate

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResponse
	Valid             bool
	NormalizedContent []byte
	DocumentHash      string
	ImageFingerprint  string
}
