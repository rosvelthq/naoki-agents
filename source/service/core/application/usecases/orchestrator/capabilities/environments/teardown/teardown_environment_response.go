package teardown

import "naokiagents/service/core/application/interfaces"

// Response reports the environments torn down and, for a reboot, the replacement row.
type Response struct {
	interfaces.UseCaseBaseResponse
	EnvironmentIDs []string
	Status         string
	ReplacementID  string
}
