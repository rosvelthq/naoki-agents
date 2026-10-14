module naokiagents/metalnode

go 1.25.0

require (
	github.com/gorilla/websocket v1.5.3
	naokiagents/services/ecosystem v0.0.0
)

replace naokiagents/services/ecosystem => ../services/ecosystem
