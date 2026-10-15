package httprequest

import (
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/tools/internal/core"
	"naokiagents/service/core/ports/output"
)

func (*Tool) ToHumanString(call output.LLMToolCall) string {
	var a struct {
		Method string `json:"method"`
		URL    string `json:"url"`
	}
	if err := core.DecodeArgsLoose(call.Arguments, &a); err != nil {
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
