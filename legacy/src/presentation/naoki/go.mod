module naokiagents/presentation/naoki

go 1.25

replace (
	naokiagents/adapters/auth/static => ../../adapters/auth/static
	naokiagents/adapters/contextmanager => ../../adapters/contextmanager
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
	naokiagents/adapters/toolprovider/brave => ../../adapters/toolprovider/brave
	naokiagents/adapters/toolprovider/composite => ../../adapters/toolprovider/composite
	naokiagents/adapters/toolprovider/duckduckgo => ../../adapters/toolprovider/duckduckgo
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
	naokiagents/adapters/contextmanager v0.0.0
	naokiagents/adapters/issuestore/sqlite v0.0.0
	naokiagents/adapters/issuetracker/builtin/sqlite v0.0.0-00010101000000-000000000000
	naokiagents/adapters/issuetracker/notion v0.0.0
	naokiagents/adapters/jobqueue/sqlite v0.0.0
	naokiagents/adapters/llmclient/anthropic v0.0.0
	naokiagents/adapters/llmclient/deepseek v0.0.0
	naokiagents/adapters/llmclient/openai v0.0.0
	naokiagents/adapters/projectregistry/sqlite v0.0.0
	naokiagents/adapters/resolutionengine/hatsu1 v0.0.0
	naokiagents/adapters/resolutionengine/hatsu2 v0.0.0
	naokiagents/adapters/resolutionengine/muttsu1 v0.0.0
	naokiagents/adapters/schemastore/sqlite v0.0.0
	naokiagents/adapters/toolprovider/brave v0.0.0
	naokiagents/adapters/toolprovider/composite v0.0.0
	naokiagents/adapters/toolprovider/duckduckgo v0.0.0
	naokiagents/adapters/toolprovider/mcpbeta v0.0.0
	naokiagents/adapters/toolprovider/multirepo v0.0.0
	naokiagents/adapters/toolprovider/platform v0.0.0
	naokiagents/adapters/workspace/git v0.0.0
	naokiagents/core v0.0.0
	naokiagents/infrastructure/notion v0.0.0
	naokiagents/infrastructure/sqlite v0.0.0
)

require (
	github.com/andybalholm/cascadia v1.3.3 // indirect
	github.com/araddon/dateparse v0.0.0-20210429162001-6b43995a97de // indirect
	github.com/dustin/go-humanize v1.0.1 // indirect
	github.com/go-shiori/dom v0.0.0-20230515143342-73569d674e1c // indirect
	github.com/go-shiori/go-readability v0.0.0-20251205110129-5db1dc9836f0 // indirect
	github.com/gogs/chardet v0.0.0-20211120154057-b7413eaefb8f // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/mattn/go-isatty v0.0.20 // indirect
	github.com/ncruces/go-strftime v1.0.0 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	golang.org/x/exp v0.0.0-20251023183803-a4bb9ffd2546 // indirect
	golang.org/x/net v0.35.0 // indirect
	golang.org/x/sys v0.37.0 // indirect
	golang.org/x/text v0.22.0 // indirect
	modernc.org/libc v1.67.6 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.11.0 // indirect
	modernc.org/sqlite v1.46.1 // indirect
)
