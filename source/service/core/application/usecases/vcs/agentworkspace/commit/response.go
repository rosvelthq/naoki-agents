package commit

import "naokiagents/service/core/application/interfaces"

// Response returns the SHA of the new commit. The agent uses it to report
// progress upstream (e.g. attach it to a task thread).
type Response struct {
	interfaces.UseCaseBaseResult
	SHA string
}
