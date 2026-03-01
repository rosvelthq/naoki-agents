package agent

import (
	"codara/core/lib/params"
	"codara/core/lib/tools"
)

func done(p map[string]interface{}) tools.Result {
	return tools.Ok("done", "%s", params.PStr(p, "summary"))
}
