package create

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	AccountID    string
	TicketID     string
	Route        string
	Selector     string
	Label        string
	AnchorX      float64
	AnchorY      float64
	PageX        float64
	PageY        float64
	FirstMessage string
}
