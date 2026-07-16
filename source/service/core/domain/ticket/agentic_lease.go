package ticket

// AgenticLeaseAcquireResult reports the outcome of an agentic send-lease acquire.
type AgenticLeaseAcquireResult string

const (
	AgenticLeaseAcquired AgenticLeaseAcquireResult = "acquired"
	AgenticLeaseBusy     AgenticLeaseAcquireResult = "busy"
	AgenticLeaseNotFound AgenticLeaseAcquireResult = "not_found"
)
