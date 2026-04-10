module naokiagents/adapters/httpapi/platform

go 1.25.0

replace (
	naokiagents/adapters/issuetracker/builtin/sqlite => ../../issuetracker/builtin/sqlite
	naokiagents/adapters/issuetracker/notion => ../../issuetracker/notion
	naokiagents/core => ../../../core
	naokiagents/infrastructure/notion => ../../../infrastructure/notion
	naokiagents/infrastructure/sqlite => ../../../infrastructure/sqlite
)

require (
	modernc.org/sqlite v1.48.1
	naokiagents/adapters/issuetracker/builtin/sqlite v0.0.0-00010101000000-000000000000
	naokiagents/adapters/issuetracker/notion v0.0.0
	naokiagents/core v0.0.0
	naokiagents/infrastructure/notion v0.0.0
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
)
