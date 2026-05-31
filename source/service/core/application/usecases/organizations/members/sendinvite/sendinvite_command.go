package sendinvite

import "naokiagents/service/core/application/interfaces"

// Command is built by the driving adapter from job.Payload.
type Command struct {
	interfaces.UseCaseBaseCommand
	To      string
	From    string
	Subject string
	HTML    string
	Text    string
}
