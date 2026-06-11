package postgresql

import (
	"encoding/json"

	"naokiagents/service/core/domain/organization"
)

func relToColumns(rel organization.DirectiveRel) (agents, projects, repos, globs, jobKinds []byte, err error) {
	rel = organization.SanitizeDirectiveRel(rel)
	agents, err = json.Marshal(rel.Agents)
	if err != nil {
		return
	}
	projects, err = json.Marshal(rel.Projects)
	if err != nil {
		return
	}
	repos, err = json.Marshal(rel.Repositories)
	if err != nil {
		return
	}
	globs, err = json.Marshal(rel.Globs)
	if err != nil {
		return
	}
	jobKinds, err = json.Marshal(rel.JobKinds)
	return
}

func relFromColumns(agents, projects, repos, globs, jobKinds []byte) (organization.DirectiveRel, error) {
	var rel organization.DirectiveRel
	if err := json.Unmarshal(agents, &rel.Agents); err != nil {
		return rel, err
	}
	if err := json.Unmarshal(projects, &rel.Projects); err != nil {
		return rel, err
	}
	if err := json.Unmarshal(repos, &rel.Repositories); err != nil {
		return rel, err
	}
	if err := json.Unmarshal(globs, &rel.Globs); err != nil {
		return rel, err
	}
	if err := json.Unmarshal(jobKinds, &rel.JobKinds); err != nil {
		return rel, err
	}
	return organization.SanitizeDirectiveRel(rel), nil
}
