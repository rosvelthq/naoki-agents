package job

// Keys are the handles an enqueuer declares for a job so the queue can find
// it without reading its payload. The queue treats them as opaque strings;
// these constructors fix the format Naoki's enqueuers and readers share.

// TicketKey is the key of a job that concerns the ticket.
func TicketKey(ticketID string) string { return "ticket:" + ticketID }

// ProjectKey is the key of a job that concerns the project.
func ProjectKey(projectID string) string { return "project:" + projectID }

// RepositoryKey is the key of a job that concerns the repository.
func RepositoryKey(repositoryID string) string { return "repo:" + repositoryID }
