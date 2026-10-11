package httprequest

import (
	"fmt"
	"strings"

	"naokiagents/platform/llm"
	"naokiagents/services/agentruntime/tools/core"
)

func (*Tool) ToHumanString(call llm.ToolCall) string {
	var a struct {
		Method string `json:"method"`
		URL    string `json:"url"`
	}
	if err := core.DecodeArgs(call.Arguments, &a); err != nil {
		return Name
	}
	method := strings.ToUpper(strings.TrimSpace(a.Method))
	url := core.TruncateHuman(a.URL, core.MaxHumanLen)
	if method != "" && url != "" {
		return fmt.Sprintf("%s %s", method, url)
	}
	if url != "" {
		return url
	}
	return Name
}
