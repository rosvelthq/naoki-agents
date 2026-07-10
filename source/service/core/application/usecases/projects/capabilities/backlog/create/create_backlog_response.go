package create

import "naokiagents/service/core/application/interfaces"

// Response holds the result of creating a project from a backlog.
type Response struct {
	interfaces.UseCaseBaseResponse
	ProjectID               string
	ProjectName             string
	TrackerID               string
	TicketID                string
	TicketsCreated          int
	AgentID                 string
	AgentName               string
	SkillID                 string
	SkillName               string
	TechSkillID             string
	TechSkillName           string
	SpecializedSkills       []SkillRef
	RepositoriesInitialized []RepositoryInitializationRef
	// MCPServersLinked lists the MCP connection names successfully linked to the
	// new project. Empty when none were requested.
	MCPServersLinked []string
}

type SkillRef struct {
	ID   string
	Name string
}

type RepositoryInitializationRef struct {
	Name       string
	Role       string
	TemplateID string
	JobID      string
}
