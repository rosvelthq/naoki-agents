package create

import (
	"naokiagents/service/core/application/interfaces"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	ID              string
	Name            string
	Description     string
	Status          string
	Substatus       string
	ChatThreadID    string
	WorklogThreadID string
}
