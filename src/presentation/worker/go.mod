module naokiagents/presentation/worker

go 1.25

replace (
	naokiagents/adapters/issuetracker/notion => ../../adapters/issuetracker/notion
	naokiagents/adapters/jobqueue/sqlite => ../../adapters/jobqueue/sqlite
	naokiagents/adapters/llmclient/deepseek => ../../adapters/llmclient/deepseek
	naokiagents/adapters/toolprovider/mcpbeta => ../../adapters/toolprovider/mcpbeta
	naokiagents/adapters/toolprovider/platform => ../../adapters/toolprovider/platform
	naokiagents/adapters/workspace/git => ../../adapters/workspace/git
	naokiagents/core => ../../core
	naokiagents/infrastructure/sqlite => ../../infrastructure/sqlite
)
