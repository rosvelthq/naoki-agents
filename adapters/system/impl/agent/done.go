package agent

import "codara/core/domain"

func done(p map[string]interface{}) domain.ToolResult {
	return domain.Ok("done", "%s", domain.PStr(p, "summary"))
}
