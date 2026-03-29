package tracker

import (
	"encoding/json"
	"time"
)

// Internal field constants for issue field mapping.
const (
	FieldTitle       = "title"
	FieldDescription = "description"
	FieldStatus      = "status"
	FieldPriority    = "priority"
	FieldDueDate     = "due_date"
	FieldAssignee    = "assignee"
	FieldComments    = "comments"
	FieldExternalID  = "external_id"
)

// DiscoveryResult holds the outcome of schema discovery for a tracker.
type DiscoveryResult struct {
	TrackerID           string
	RawSchema           json.RawMessage
	FieldMappings       []FieldMapping
	ProcessableStatuses []string
	DiscoveredAt        time.Time
}

// FieldMapping maps an internal issue field to an external tracker field.
type FieldMapping struct {
	ID                string
	TrackerID         string
	InternalField     string
	ExternalFieldKey  string
	ExternalFieldPath string
	ExternalFieldType string
	ValueMappings     []ValueMapping
}

// ValueMapping maps an external enum value to an internal value.
type ValueMapping struct {
	ID             string
	FieldMappingID string
	ExternalValue  string
	InternalValue  string
}
