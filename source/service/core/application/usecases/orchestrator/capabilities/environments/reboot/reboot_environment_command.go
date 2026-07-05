package reboot

import "naokiagents/service/core/application/interfaces"

type Mode string

const (
	ModeSoft Mode = "soft"
	ModeHard Mode = "hard"
)

type Command struct {
	interfaces.UseCaseBaseCommand
	EnvironmentID string
	Mode          Mode
	CreatedBy     string
}
