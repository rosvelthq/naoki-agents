module naokiagents/service/presentation/service

go 1.25.0

require (
	github.com/jackc/pgx/v5 v5.9.2
	github.com/stripe/stripe-go/v82 v82.5.1
	naokiagents/service/adapters/authprovider/supabase v0.0.0
	naokiagents/service/adapters/billingprovider/mock v0.0.0
	naokiagents/service/adapters/billingprovider/noop v0.0.0
	naokiagents/service/adapters/billingprovider/stripe v0.0.0
	naokiagents/service/adapters/broadcastpublisher/supabase v0.0.0
	naokiagents/service/adapters/emailsender/smtp v0.0.0
	naokiagents/service/adapters/httpapi/platform v0.0.0
	naokiagents/service/adapters/imagebuilder/codebuild v0.0.0
	naokiagents/service/adapters/imagebuilder/ecs v0.0.0
	naokiagents/service/adapters/imagebuilder/localregistry v0.0.0
	naokiagents/service/adapters/imagebuilder/microvm v0.0.0
	naokiagents/service/adapters/imagesmoker/runtime v0.0.0
	naokiagents/service/adapters/installstatesigner/hmac v0.0.0
	naokiagents/service/adapters/jobqueue/jobmachine v0.0.0
	naokiagents/service/adapters/keywrapper/awskms v0.0.0
	naokiagents/service/adapters/keywrapper/local v0.0.0
	naokiagents/service/adapters/llmclient/anthropic v0.0.0
	naokiagents/service/adapters/llmclient/deepseek v0.0.0
	naokiagents/service/adapters/llmclient/gemini v0.0.0
	naokiagents/service/adapters/llmclient/mock v0.0.0
	naokiagents/service/adapters/llmclient/openai v0.0.0
	naokiagents/service/adapters/logging/postgres v0.0.0
	naokiagents/service/adapters/logging/slog v0.0.0
	naokiagents/service/adapters/mcpclient/streamablehttp v0.0.0
	naokiagents/service/adapters/mcpoauth/httpclient v0.0.0-00010101000000-000000000000
	naokiagents/service/adapters/naokifileblobreader/github v0.0.0
	naokiagents/service/adapters/naokifileparser/yaml v0.0.0
	naokiagents/service/adapters/objectstore/supabase v0.0.0
	naokiagents/service/adapters/outbound v0.0.0
	naokiagents/service/adapters/permissionenforcer v0.0.0
	naokiagents/service/adapters/repositories/accountrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/actionrunrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/appvarsrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/billingeventrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/billingoverriderepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/billingplanrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/billingsubscriptionrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/bucketrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/chatrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/environmentrepository/postgresql v0.0.0-00010101000000-000000000000
	naokiagents/service/adapters/repositories/invitetokenrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/llmorgcredentialrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/llmorgmodelrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/llmspendlimitrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/llmusagerepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/mcpconnectionstore/postgresql v0.0.0
	naokiagents/service/adapters/repositories/mcpserverrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/memorymaintenance/postgresql v0.0.0
	naokiagents/service/adapters/repositories/messageattachmentrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/naokifilerepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/objectrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/organizationrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/orgdatakeyrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/orgrolerepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/orgruntimesettingsrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/orgsubstatusrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/prjrolerepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/projectmemberrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/projectrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/projectvariables/postgresql v0.0.0
	naokiagents/service/adapters/repositories/repoimagebuildrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/sessionstaterepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/slackintegrationrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/supabaseintegrations/postgresql v0.0.0-00010101000000-000000000000
	naokiagents/service/adapters/repositories/threadrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/ticketeventrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/ticketrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/tickettrackerrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/ticketvariableoverlays/postgresql v0.0.0
	naokiagents/service/adapters/repositories/vcsinstallationrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/vcsrepositorylinkrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/vcsrepositoryrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/vcsuseridentityrepository/postgresql v0.0.0
	naokiagents/service/adapters/slackprovider/slack v0.0.0
	naokiagents/service/adapters/supabasemanagement/httpclient v0.0.0-00010101000000-000000000000
	naokiagents/service/adapters/txmanager/postgresql v0.0.0
	naokiagents/service/adapters/vcsprovider/github v0.0.0
	naokiagents/service/adapters/webfetch/readability v0.0.0
	naokiagents/service/adapters/websearch/tavily v0.0.0
	naokiagents/service/adapters/workers v0.0.0
	naokiagents/service/core/application v0.0.0
	naokiagents/service/core/application/services/currentorganization v0.0.0
	naokiagents/service/core/ports v0.0.0
	naokiagents/service/infrastructure/di v0.0.0
	naokiagents/service/infrastructure/postgresql v0.0.0
	naokiagents/service/infrastructure/retry v0.0.0
	naokiagents/services/conversations v0.0.0
	naokiagents/services/ecosystem v0.0.0
	naokiagents/services/ecosystem/docker v0.0.0
	naokiagents/services/ecosystem/mock v0.0.0
	naokiagents/services/jobmachine v0.0.0
)

require (
	cloud.google.com/go/compute/metadata v0.9.0 // indirect
	github.com/MY-RV/goxdi v0.1.0 // indirect
	github.com/aws/aws-sdk-go-v2 v1.36.3 // indirect
	github.com/aws/aws-sdk-go-v2/config v1.29.9 // indirect
	github.com/aws/aws-sdk-go-v2/credentials v1.17.62 // indirect
	github.com/aws/aws-sdk-go-v2/feature/ec2/imds v1.16.30 // indirect
	github.com/aws/aws-sdk-go-v2/internal/configsources v1.3.34 // indirect
	github.com/aws/aws-sdk-go-v2/internal/endpoints/v2 v2.6.34 // indirect
	github.com/aws/aws-sdk-go-v2/internal/ini v1.8.3 // indirect
	github.com/aws/aws-sdk-go-v2/service/codebuild v1.56.0 // indirect
	github.com/aws/aws-sdk-go-v2/service/ecr v1.43.1 // indirect
	github.com/aws/aws-sdk-go-v2/service/internal/accept-encoding v1.12.3 // indirect
	github.com/aws/aws-sdk-go-v2/service/internal/presigned-url v1.12.15 // indirect
	github.com/aws/aws-sdk-go-v2/service/kms v1.38.1 // indirect
	github.com/aws/aws-sdk-go-v2/service/sso v1.25.1 // indirect
	github.com/aws/aws-sdk-go-v2/service/ssooidc v1.29.1 // indirect
	github.com/aws/aws-sdk-go-v2/service/sts v1.33.17 // indirect
	github.com/aws/smithy-go v1.22.2 // indirect
	github.com/google/jsonschema-go v0.4.3 // indirect
	github.com/gorilla/websocket v1.5.3 // indirect
	github.com/modelcontextprotocol/go-sdk v1.6.1 // indirect
	github.com/segmentio/asm v1.1.3 // indirect
	github.com/segmentio/encoding v0.5.4 // indirect
	github.com/yosida95/uritemplate/v3 v3.0.2 // indirect
	golang.org/x/oauth2 v0.35.0 // indirect
	naokiagents/service/adapters/repositories/conversationsbridge v0.0.0 // indirect
	naokiagents/services/previewagent v0.0.0 // indirect
)

require (
	github.com/Azure/go-ansiterm v0.0.0-20250102033503-faa5f7b0171c // indirect
	github.com/Microsoft/go-winio v0.6.2 // indirect
	github.com/cenkalti/backoff/v5 v5.0.3 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/distribution/reference v0.6.0 // indirect
	github.com/docker/docker v27.1.1+incompatible // indirect
	github.com/docker/go-connections v0.5.0 // indirect
	github.com/docker/go-units v0.5.0 // indirect
	github.com/felixge/httpsnoop v1.0.4 // indirect
	github.com/go-logr/logr v1.4.3 // indirect
	github.com/go-logr/stdr v1.2.2 // indirect
	github.com/gogo/protobuf v1.3.2 // indirect
	github.com/golang-jwt/jwt/v5 v5.3.1 // indirect
	github.com/google/go-github/v68 v68.0.0 // indirect
	github.com/google/go-querystring v1.1.0 // indirect
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/puddle/v2 v2.2.2 // indirect
	github.com/lib/pq v1.12.3 // indirect
	github.com/moby/docker-image-spec v1.3.1 // indirect
	github.com/opencontainers/go-digest v1.0.0 // indirect
	github.com/opencontainers/image-spec v1.1.1 // indirect
	github.com/pkg/errors v0.9.1 // indirect
	go.opentelemetry.io/auto/sdk v1.2.1 // indirect
	go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp v0.68.0 // indirect
	go.opentelemetry.io/otel v1.44.0 // indirect
	go.opentelemetry.io/otel/exporters/otlp/otlptrace v1.43.0 // indirect
	go.opentelemetry.io/otel/metric v1.44.0 // indirect
	go.opentelemetry.io/otel/trace v1.44.0 // indirect
	go.opentelemetry.io/proto/otlp v1.10.0 // indirect
	golang.org/x/net v0.52.0 // indirect
	golang.org/x/sync v0.22.0 // indirect
	golang.org/x/sys v0.42.0 // indirect
	golang.org/x/term v0.41.0 // indirect
	golang.org/x/text v0.41.0 // indirect
	google.golang.org/genproto/googleapis/api v0.0.0-20260401024825-9d38bb4040a9 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20260401024825-9d38bb4040a9 // indirect
	google.golang.org/grpc v1.80.0 // indirect
	google.golang.org/protobuf v1.36.11 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
	naokiagents/service/adapters/llmclient/openaicompat v0.0.0 // indirect
	naokiagents/service/adapters/repositories/orgagentrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/orgdirectiverepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/orgnoterepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/orgskillrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/platformnoterepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/templaterepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/ticketagentrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/ticketmemberrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/usernoterepository/postgresql v0.0.0
	naokiagents/service/core/domain v0.0.0
)

replace (
	naokiagents/service/adapters/authprovider/supabase => ../../adapters/authprovider/supabase
	naokiagents/service/adapters/billingprovider/mock => ../../adapters/billingprovider/mock
	naokiagents/service/adapters/billingprovider/noop => ../../adapters/billingprovider/noop
	naokiagents/service/adapters/billingprovider/stripe => ../../adapters/billingprovider/stripe
	naokiagents/service/adapters/broadcastpublisher/supabase => ../../adapters/broadcastpublisher/supabase
	naokiagents/service/adapters/emailsender/smtp => ../../adapters/emailsender/smtp
	naokiagents/service/adapters/httpapi/platform => ../../adapters/httpapi/platform
	naokiagents/service/adapters/imagebuilder/codebuild => ../../adapters/imagebuilder/codebuild
	naokiagents/service/adapters/imagebuilder/ecs => ../../adapters/imagebuilder/ecs
	naokiagents/service/adapters/imagebuilder/localregistry => ../../adapters/imagebuilder/localregistry
	naokiagents/service/adapters/imagebuilder/microvm => ../../adapters/imagebuilder/microvm
	naokiagents/service/adapters/imagesmoker/runtime => ../../adapters/imagesmoker/runtime
	naokiagents/service/adapters/installstatesigner/hmac => ../../adapters/installstatesigner/hmac
	naokiagents/service/adapters/jobqueue/jobmachine => ../../adapters/jobqueue/jobmachine
	naokiagents/service/adapters/keywrapper/awskms => ../../adapters/keywrapper/awskms
	naokiagents/service/adapters/keywrapper/local => ../../adapters/keywrapper/local
	naokiagents/service/adapters/llmclient/anthropic => ../../adapters/llmclient/anthropic
	naokiagents/service/adapters/llmclient/deepseek => ../../adapters/llmclient/deepseek
	naokiagents/service/adapters/llmclient/gemini => ../../adapters/llmclient/gemini
	naokiagents/service/adapters/llmclient/mock => ../../adapters/llmclient/mock
	naokiagents/service/adapters/llmclient/openai => ../../adapters/llmclient/openai
	naokiagents/service/adapters/llmclient/openaicompat => ../../adapters/llmclient/openaicompat
	naokiagents/service/adapters/logging/postgres => ../../adapters/logging/postgres
	naokiagents/service/adapters/logging/slog => ../../adapters/logging/slog
	naokiagents/service/adapters/mcpclient/mock => ../../adapters/mcpclient/mock
	naokiagents/service/adapters/mcpclient/streamablehttp => ../../adapters/mcpclient/streamablehttp
	naokiagents/service/adapters/mcpoauth/httpclient => ../../adapters/mcpoauth/httpclient
	naokiagents/service/adapters/naokifileblobreader/github => ../../adapters/naokifileblobreader/github
	naokiagents/service/adapters/naokifileparser/yaml => ../../adapters/naokifileparser/yaml
	naokiagents/service/adapters/objectstore/supabase => ../../adapters/objectstore/supabase
	naokiagents/service/adapters/outbound => ../../adapters/outbound
	naokiagents/service/adapters/permissionenforcer => ../../adapters/permissionenforcer
	naokiagents/service/adapters/repositories/accountrepository/postgresql => ../../adapters/repositories/accountrepository/postgresql
	naokiagents/service/adapters/repositories/actionrunrepository/postgresql => ../../adapters/repositories/actionrunrepository/postgresql
	naokiagents/service/adapters/repositories/appvarsrepository/postgresql => ../../adapters/repositories/appvarsrepository/postgresql
	naokiagents/service/adapters/repositories/billingeventrepository/postgresql => ../../adapters/repositories/billingeventrepository/postgresql
	naokiagents/service/adapters/repositories/billingoverriderepository/postgresql => ../../adapters/repositories/billingoverriderepository/postgresql
	naokiagents/service/adapters/repositories/billingplanrepository/postgresql => ../../adapters/repositories/billingplanrepository/postgresql
	naokiagents/service/adapters/repositories/billingsubscriptionrepository/postgresql => ../../adapters/repositories/billingsubscriptionrepository/postgresql
	naokiagents/service/adapters/repositories/bucketrepository/postgresql => ../../adapters/repositories/bucketrepository/postgresql
	naokiagents/service/adapters/repositories/chatrepository/postgresql => ../../adapters/repositories/chatrepository/postgresql
	naokiagents/service/adapters/repositories/conversationsbridge => ../../adapters/repositories/conversationsbridge
	naokiagents/service/adapters/repositories/environmentrepository/postgresql => ../../adapters/repositories/environmentrepository/postgresql
	naokiagents/service/adapters/repositories/invitetokenrepository/postgresql => ../../adapters/repositories/invitetokenrepository/postgresql
	naokiagents/service/adapters/repositories/llmorgcredentialrepository/postgresql => ../../adapters/repositories/llmorgcredentialrepository/postgresql
	naokiagents/service/adapters/repositories/llmorgmodelrepository/postgresql => ../../adapters/repositories/llmorgmodelrepository/postgresql
	naokiagents/service/adapters/repositories/llmspendlimitrepository/postgresql => ../../adapters/repositories/llmspendlimitrepository/postgresql
	naokiagents/service/adapters/repositories/llmusagerepository/postgresql => ../../adapters/repositories/llmusagerepository/postgresql
	naokiagents/service/adapters/repositories/mcpconnectionstore/postgresql => ../../adapters/repositories/mcpconnectionstore/postgresql
	naokiagents/service/adapters/repositories/mcpserverrepository/postgresql => ../../adapters/repositories/mcpserverrepository/postgresql
	naokiagents/service/adapters/repositories/memorymaintenance/postgresql => ../../adapters/repositories/memorymaintenance/postgresql
	naokiagents/service/adapters/repositories/messageattachmentrepository/postgresql => ../../adapters/repositories/messageattachmentrepository/postgresql
	naokiagents/service/adapters/repositories/naokifilerepository/postgresql => ../../adapters/repositories/naokifilerepository/postgresql
	naokiagents/service/adapters/repositories/objectrepository/postgresql => ../../adapters/repositories/objectrepository/postgresql
	naokiagents/service/adapters/repositories/organizationrepository/postgresql => ../../adapters/repositories/organizationrepository/postgresql
	naokiagents/service/adapters/repositories/orgdatakeyrepository/postgresql => ../../adapters/repositories/orgdatakeyrepository/postgresql
	naokiagents/service/adapters/repositories/orgrolerepository/postgresql => ../../adapters/repositories/orgrolerepository/postgresql
	naokiagents/service/adapters/repositories/orgruntimesettingsrepository/postgresql => ../../adapters/repositories/orgruntimesettingsrepository/postgresql
	naokiagents/service/adapters/repositories/orgsubstatusrepository/postgresql => ../../adapters/repositories/orgsubstatusrepository/postgresql
	naokiagents/service/adapters/repositories/prjrolerepository/postgresql => ../../adapters/repositories/prjrolerepository/postgresql
	naokiagents/service/adapters/repositories/projectmemberrepository/postgresql => ../../adapters/repositories/projectmemberrepository/postgresql
	naokiagents/service/adapters/repositories/projectrepository/postgresql => ../../adapters/repositories/projectrepository/postgresql
	naokiagents/service/adapters/repositories/projectvariables/postgresql => ../../adapters/repositories/projectvariables/postgresql
	naokiagents/service/adapters/repositories/repoimagebuildrepository/postgresql => ../../adapters/repositories/repoimagebuildrepository/postgresql
	naokiagents/service/adapters/repositories/sessionstaterepository/postgresql => ../../adapters/repositories/sessionstaterepository/postgresql
	naokiagents/service/adapters/repositories/slackintegrationrepository/postgresql => ../../adapters/repositories/slackintegrationrepository/postgresql
	naokiagents/service/adapters/repositories/supabaseintegrations/postgresql => ../../adapters/repositories/supabaseintegrations/postgresql
	naokiagents/service/adapters/repositories/threadrepository/postgresql => ../../adapters/repositories/threadrepository/postgresql
	naokiagents/service/adapters/repositories/ticketeventrepository/postgresql => ../../adapters/repositories/ticketeventrepository/postgresql
	naokiagents/service/adapters/repositories/ticketrepository/postgresql => ../../adapters/repositories/ticketrepository/postgresql
	naokiagents/service/adapters/repositories/tickettrackerrepository/postgresql => ../../adapters/repositories/tickettrackerrepository/postgresql
	naokiagents/service/adapters/repositories/ticketvariableoverlays/postgresql => ../../adapters/repositories/ticketvariableoverlays/postgresql
	naokiagents/service/adapters/repositories/vcsinstallationrepository/postgresql => ../../adapters/repositories/vcsinstallationrepository/postgresql
	naokiagents/service/adapters/repositories/vcsrepositorylinkrepository/postgresql => ../../adapters/repositories/vcsrepositorylinkrepository/postgresql
	naokiagents/service/adapters/repositories/vcsrepositoryrepository/postgresql => ../../adapters/repositories/vcsrepositoryrepository/postgresql
	naokiagents/service/adapters/repositories/vcsuseridentityrepository/postgresql => ../../adapters/repositories/vcsuseridentityrepository/postgresql
	naokiagents/service/adapters/slackprovider/slack => ../../adapters/slackprovider/slack
	naokiagents/service/adapters/supabasemanagement/httpclient => ../../adapters/supabasemanagement/httpclient
	naokiagents/service/adapters/txmanager/postgresql => ../../adapters/txmanager/postgresql
	naokiagents/service/adapters/vcsprovider/github => ../../adapters/vcsprovider/github
	naokiagents/service/adapters/webfetch/readability => ../../adapters/webfetch/readability
	naokiagents/service/adapters/websearch/tavily => ../../adapters/websearch/tavily
	naokiagents/service/adapters/workers => ../../adapters/workers
	naokiagents/service/core/application => ../../core/application
	naokiagents/service/core/application/services/currentorganization => ../../core/application/services/currentorganization
	naokiagents/service/core/domain => ../../core/domain
	naokiagents/service/core/ports => ../../core/ports
	naokiagents/service/infrastructure/di => ../../infrastructure/di
	naokiagents/service/infrastructure/postgresql => ../../infrastructure/postgresql
	naokiagents/service/infrastructure/retry => ../../infrastructure/retry
	naokiagents/services/conversations => ../../../services/conversations
	naokiagents/services/ecosystem => ../../../services/ecosystem
	naokiagents/services/ecosystem/docker => ../../../services/ecosystem/docker
	naokiagents/services/ecosystem/mock => ../../../services/ecosystem/mock
	naokiagents/services/jobmachine => ../../../services/jobmachine
	naokiagents/services/previewagent => ../../../services/previewagent
)

replace naokiagents/service/adapters/repositories/templaterepository/postgresql => ../../adapters/repositories/templaterepository/postgresql

replace naokiagents/service/adapters/repositories/orgagentrepository/postgresql => ../../adapters/repositories/orgagentrepository/postgresql

replace naokiagents/service/adapters/repositories/orgdirectiverepository/postgresql => ../../adapters/repositories/orgdirectiverepository/postgresql

replace naokiagents/service/adapters/repositories/orgnoterepository/postgresql => ../../adapters/repositories/orgnoterepository/postgresql

replace naokiagents/service/adapters/repositories/platformnoterepository/postgresql => ../../adapters/repositories/platformnoterepository/postgresql

replace naokiagents/service/adapters/repositories/usernoterepository/postgresql => ../../adapters/repositories/usernoterepository/postgresql

replace naokiagents/service/adapters/repositories/orgskillrepository/postgresql => ../../adapters/repositories/orgskillrepository/postgresql

replace naokiagents/service/adapters/repositories/ticketagentrepository/postgresql => ../../adapters/repositories/ticketagentrepository/postgresql

replace naokiagents/service/adapters/repositories/ticketmemberrepository/postgresql => ../../adapters/repositories/ticketmemberrepository/postgresql
