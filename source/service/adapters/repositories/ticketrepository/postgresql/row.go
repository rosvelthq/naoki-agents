package postgresql

import (
	"database/sql"
	"time"

	"naokiagents/service/core/domain/ticket"
)

func ticketFromScannable(
	id, organizationID, trackerID, kind, status, substatus, name, description string,
	priority int,
	confidence sql.NullInt64,
	effort sql.NullString,
	creator sql.NullString,
	assignedAgent sql.NullString,
	due sql.NullTime,
	purpose sql.NullString,
	agentic sql.NullString,
	activeValueTarget, activeRunMode string,
	originThread sql.NullString,
	originPosition sql.NullInt64,
	createdAt, updatedAt time.Time,
) *ticket.Ticket {
	k := ticket.KindStandard
	if kind != "" {
		k = ticket.Kind(kind)
	}
	if activeValueTarget == "" {
		activeValueTarget = "development"
	}
	if activeRunMode == "" {
		activeRunMode = "run"
	}
	tk := &ticket.Ticket{
		ID:                id,
		OrganizationID:    organizationID,
		TicketTrackerID:   trackerID,
		Kind:              k,
		Status:            ticket.Status(status),
		Substatus:         substatus,
		Name:              name,
		Description:       description,
		Priority:          priority,
		Purpose:           ticket.PurposeImplementation,
		ActiveValueTarget: activeValueTarget,
		ActiveRunMode:     activeRunMode,
		CreatedAt:         createdAt,
		UpdatedAt:         updatedAt,
	}
	if agentic.Valid && agentic.String != "" {
		ag := ticket.Agentic(agentic.String)
		tk.Agentic = &ag
	}
	if confidence.Valid {
		c := int(confidence.Int64)
		tk.Confidence = &c
	}
	if effort.Valid {
		e := ticket.Effort(effort.String)
		tk.Effort = &e
	}
	if creator.Valid {
		s := creator.String
		tk.CreatorAccountID = &s
	}
	if assignedAgent.Valid {
		s := assignedAgent.String
		tk.AssignedAgentID = &s
	}
	if due.Valid {
		d := due.Time
		tk.DueDate = &d
	}
	if purpose.Valid {
		tk.Purpose = ticket.Purpose(purpose.String)
	}
	if originThread.Valid && originPosition.Valid {
		tk.Origin = &ticket.Origin{ThreadID: originThread.String, Position: originPosition.Int64}
	}
	return tk
}
