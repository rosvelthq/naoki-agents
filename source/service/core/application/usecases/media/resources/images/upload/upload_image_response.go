package upload

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResponse
	ID          string
	ObjectPath  string
	Bucket      string
	ContentType string
	Size        int64
}
