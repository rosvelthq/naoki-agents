package applypatch

import "naokiagents/platform/llm"

func (*Tool) ToHumanString(_ llm.ToolCall) string { return Name }
