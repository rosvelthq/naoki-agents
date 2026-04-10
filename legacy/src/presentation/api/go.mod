module naokiagents/presentation/api

go 1.25.0

replace (
	naokiagents/adapters/auth/static => ../../adapters/auth/static
	naokiagents/adapters/contextmanager => ../../adapters/contextmanager
	naokiagents/adapters/httpapi/platform => ../../adapters/httpapi/platform
	naokiagents/adapters/issuestore/sqlite => ../../adapters/issuestore/sqlite
	naokiagents/adapters/issuetracker/builtin/sqlite => ../../adapters/issuetracker/builtin/sqlite
	naokiagents/adapters/issuetracker/notion => ../../adapters/issuetracker/notion
	naokiagents/adapters/jobqueue/sqlite => ../../adapters/jobqueue/sqlite
	naokiagents/adapters/llmclient/anthropic => ../../adapters/llmclient/anthropic
	naokiagents/adapters/llmclient/deepseek => ../../adapters/llmclient/deepseek
	naokiagents/adapters/llmclient/openai => ../../adapters/llmclient/openai
	naokiagents/adapters/projectregistry/sqlite => ../../adapters/projectregistry/sqlite
	naokiagents/adapters/resolutionengine/hatsu1 => ../../adapters/resolutionengine/hatsu1
	naokiagents/adapters/resolutionengine/hatsu2 => ../../adapters/resolutionengine/hatsu2
	naokiagents/adapters/resolutionengine/muttsu1 => ../../adapters/resolutionengine/muttsu1
	naokiagents/adapters/schemastore/sqlite => ../../adapters/schemastore/sqlite
	naokiagents/adapters/toolprovider/composite => ../../adapters/toolprovider/composite
	naokiagents/adapters/toolprovider/mcpbeta => ../../adapters/toolprovider/mcpbeta
	naokiagents/adapters/toolprovider/multirepo => ../../adapters/toolprovider/multirepo
	naokiagents/adapters/toolprovider/platform => ../../adapters/toolprovider/platform
	naokiagents/adapters/workspace/git => ../../adapters/workspace/git
	naokiagents/core => ../../core
	naokiagents/infrastructure/notion => ../../infrastructure/notion
	naokiagents/infrastructure/sqlite => ../../infrastructure/sqlite
)

require (
	naokiagents/adapters/auth/static v0.0.0
	naokiagents/adapters/httpapi/platform v0.0.0
	naokiagents/adapters/issuetracker/builtin/sqlite v0.0.0-00010101000000-000000000000
	naokiagents/adapters/llmclient/anthropic v0.0.0
	naokiagents/adapters/llmclient/deepseek v0.0.0
	naokiagents/adapters/llmclient/openai v0.0.0
	naokiagents/adapters/projectregistry/sqlite v0.0.0
	naokiagents/adapters/schemastore/sqlite v0.0.0
	naokiagents/core v0.0.0
	naokiagents/infrastructure/sqlite v0.0.0
)

require (
	github.com/dustin/go-humanize v1.0.1 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/mattn/go-isatty v0.0.20 // indirect
	github.com/ncruces/go-strftime v1.0.0 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	golang.org/x/sys v0.42.0 // indirect
	modernc.org/libc v1.70.0 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.11.0 // indirect
	modernc.org/sqlite v1.48.1 // indirect
	naokiagents/adapters/issuetracker/notion v0.0.0 // indirect
	naokiagents/infrastructure/notion v0.0.0 // indirect
)
