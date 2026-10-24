module naokiagents/naokipod

go 1.25.0

require (
	github.com/UserExistsError/conpty v0.1.4
	github.com/creack/pty v1.1.24
	github.com/gorilla/websocket v1.5.3
	naokiagents/services/ecosystem v0.0.0
)

require golang.org/x/sys v0.47.0

require github.com/klauspost/compress v1.19.2

replace naokiagents/services/ecosystem => ../services/ecosystem
