package list

import (
	"time"

	"naokiagents/service/core/application/interfaces"
)

type SessionSummary struct {
	ID              string
	Name            string
	Status          string
	Substatus       string
	TurnCount       int
	AssignedMemberIDs []string
	UpdatedAt       time.Time
}

type Response struct {
	interfaces.UseCaseBaseResponse
	Items []SessionSummary
	Total int
}
