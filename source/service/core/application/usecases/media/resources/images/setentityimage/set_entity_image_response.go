package setentityimage

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResponse
	ImageID    string
	ObjectPath string
}
