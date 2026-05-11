package prepare

import "naokiagents/service/core/application/interfaces"

// Response reports the absolute path of the prepared workspace. The agent
// hands it to later verbs (commit, push, cleanup) unchanged.
type Response struct {
	interfaces.UseCaseBaseResult
	WorkspacePath string
}
