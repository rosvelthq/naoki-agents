module naokiagents/service/presentation/nkfile

go 1.25.0

require (
	gopkg.in/yaml.v3 v3.0.1
	naokiagents/service/adapters/imagebuilder/localregistry v0.0.0
	naokiagents/service/adapters/naokifileparser/yaml v0.0.0
	naokiagents/service/core/application v0.0.0
	naokiagents/service/core/domain v0.0.0
	naokiagents/service/core/ports v0.0.0
)

require (
	github.com/kr/text v0.2.0 // indirect
	naokiagents/platform/llm v0.0.0 // indirect
	naokiagents/platform/safenet v0.0.0 // indirect
	naokiagents/services/agentruntime v0.0.0 // indirect
	naokiagents/services/agentruntime/tools v0.0.0 // indirect
	naokiagents/services/conversations v0.0.0 // indirect
	naokiagents/services/ecosystem v0.0.0 // indirect
)

replace (
	naokiagents/platform/safenet => ../../../platform/safenet
	naokiagents/service/adapters/imagebuilder/localregistry => ../../adapters/imagebuilder/localregistry
	naokiagents/service/adapters/naokifileparser/yaml => ../../adapters/naokifileparser/yaml
	naokiagents/service/adapters/repositories/chatrepository/postgresql => ../../adapters/repositories/chatrepository/postgresql
	naokiagents/service/adapters/repositories/conversationsbridge => ../../adapters/repositories/conversationsbridge
	naokiagents/service/adapters/repositories/ticketrepository/postgresql => ../../adapters/repositories/ticketrepository/postgresql
	naokiagents/service/core/application => ../../core/application
	naokiagents/service/core/application/services/currentorganization => ../../core/application/services/currentorganization
	naokiagents/service/core/domain => ../../core/domain
	naokiagents/service/core/ports => ../../core/ports
	naokiagents/service/infrastructure/postgresql => ../../infrastructure/postgresql
	naokiagents/services/agentruntime/tools => ../../../services/agentruntime/tools
	naokiagents/services/ecosystem/docker => ../../../services/ecosystem/docker
	naokiagents/services/ecosystem/mock => ../../../services/ecosystem/mock
)

replace naokiagents/services/ecosystem => ../../../services/ecosystem

replace naokiagents/services/conversations => ../../../services/conversations

replace naokiagents/platform/llm => ../../../platform/llm

replace naokiagents/services/agentruntime => ../../../services/agentruntime
