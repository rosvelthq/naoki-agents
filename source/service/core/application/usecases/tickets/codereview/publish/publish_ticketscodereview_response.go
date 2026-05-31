package publish

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResult
	CommentID string
}
