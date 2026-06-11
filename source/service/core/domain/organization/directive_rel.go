package organization

import (
	"strings"

	domainuuid "naokiagents/service/core/domain/uuid"
)

// SanitizeDirectiveRel drops invalid entries per dimension (D-18).
func SanitizeDirectiveRel(rel DirectiveRel) DirectiveRel {
	return DirectiveRel{
		Agents:       domainuuid.FilterStrings(rel.Agents),
		Projects:     domainuuid.FilterStrings(rel.Projects),
		Repositories: domainuuid.FilterStrings(rel.Repositories),
		Globs:        filterNonEmpty(rel.Globs),
		JobKinds:     filterNonEmpty(rel.JobKinds),
	}
}

func filterNonEmpty(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		out = append(out, s)
	}
	return out
}

// MatchesDirectiveRel returns true when conditions.some holds (D-31).
func MatchesDirectiveRel(rel DirectiveRel, agentID, projectID string, repoLinkIDs []string, jobKind string) bool {
	rel = SanitizeDirectiveRel(rel)
	hasDim := false
	if len(rel.Agents) > 0 {
		hasDim = true
		for _, id := range rel.Agents {
			if id == agentID {
				return true
			}
		}
	}
	if len(rel.Projects) > 0 {
		hasDim = true
		for _, id := range rel.Projects {
			if id == projectID {
				return true
			}
		}
	}
	if len(rel.Repositories) > 0 {
		hasDim = true
		for _, want := range rel.Repositories {
			for _, have := range repoLinkIDs {
				if want == have {
					return true
				}
			}
		}
	}
	if len(rel.JobKinds) > 0 {
		hasDim = true
		for _, k := range rel.JobKinds {
			if k == jobKind {
				return true
			}
		}
	}
	if len(rel.Globs) > 0 {
		hasDim = true
		// v1: globs included in prompt when directive matches other dims; glob alone matches.
		return true
	}
	if !hasDim {
		return true
	}
	return false
}
