module naokiagents/service/presentation/service

go 1.25.0

require (
	github.com/jackc/pgx/v5 v5.9.1
	naokiagents/service/adapters/authprovider/supabase v0.0.0
	naokiagents/service/adapters/container/kata v0.0.0-00010101000000-000000000000
	naokiagents/service/adapters/container/mock v0.0.0
	naokiagents/service/adapters/gitworkspace/shell v0.0.0
	naokiagents/service/adapters/httpapi/platform v0.0.0
	naokiagents/service/adapters/installstatesigner/hmac v0.0.0
	naokiagents/service/adapters/jobqueue/postgresql v0.0.0
	naokiagents/service/adapters/llmclient/deepseek v0.0.0
	naokiagents/service/adapters/llmclient/mock v0.0.0
	naokiagents/service/adapters/repositories/accountrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/organizationrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/projectrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/ticketevaluationrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/ticketrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/tickettrackerrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/vcsinstallationrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/vcsrepositorylinkrepository/postgresql v0.0.0
	naokiagents/service/adapters/repositories/vcsuseridentityrepository/postgresql v0.0.0
	naokiagents/service/adapters/txmanager/postgresql v0.0.0
	naokiagents/service/adapters/vcsprovider/github v0.0.0
	naokiagents/service/adapters/workers v0.0.0
	naokiagents/service/core/application v0.0.0
	naokiagents/service/core/domain v0.0.0
	naokiagents/service/core/ports v0.0.0
	naokiagents/service/infrastructure/postgresql v0.0.0
)

require (
	github.com/AdaLogics/go-fuzz-headers v0.0.0-20240806141605-e8a1dd7889d6 // indirect
	github.com/AdamKorcz/go-118-fuzz-build v0.0.0-20231105174938-2b5cbb29f3e2 // indirect
	github.com/Microsoft/go-winio v0.6.2 // indirect
	github.com/Microsoft/hcsshim v0.12.9 // indirect
	github.com/containerd/cgroups/v3 v3.0.3 // indirect
	github.com/containerd/containerd/api v1.8.0 // indirect
	github.com/containerd/containerd/v2 v2.0.8 // indirect
	github.com/containerd/continuity v0.4.4 // indirect
	github.com/containerd/errdefs v1.0.0 // indirect
	github.com/containerd/errdefs/pkg v0.3.0 // indirect
	github.com/containerd/fifo v1.1.0 // indirect
	github.com/containerd/go-cni v1.1.12 // indirect
	github.com/containerd/log v0.1.0 // indirect
	github.com/containerd/platforms v1.0.0-rc.1 // indirect
	github.com/containerd/plugin v1.0.0 // indirect
	github.com/containerd/ttrpc v1.2.7 // indirect
	github.com/containerd/typeurl/v2 v2.2.3 // indirect
	github.com/containernetworking/cni v1.2.3 // indirect
	github.com/cyphar/filepath-securejoin v0.5.1 // indirect
	github.com/distribution/reference v0.6.0 // indirect
	github.com/felixge/httpsnoop v1.0.4 // indirect
	github.com/go-logr/logr v1.4.2 // indirect
	github.com/go-logr/stdr v1.2.2 // indirect
	github.com/gogo/protobuf v1.3.2 // indirect
	github.com/golang-jwt/jwt/v5 v5.2.2 // indirect
	github.com/golang/groupcache v0.0.0-20210331224755-41bb18bfe9da // indirect
	github.com/google/go-cmp v0.6.0 // indirect
	github.com/google/go-github/v68 v68.0.0 // indirect
	github.com/google/go-querystring v1.1.0 // indirect
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/puddle/v2 v2.2.2 // indirect
	github.com/klauspost/compress v1.17.11 // indirect
	github.com/moby/locker v1.0.1 // indirect
	github.com/moby/sys/mountinfo v0.7.2 // indirect
	github.com/moby/sys/sequential v0.6.0 // indirect
	github.com/moby/sys/signal v0.7.1 // indirect
	github.com/moby/sys/user v0.3.0 // indirect
	github.com/moby/sys/userns v0.1.0 // indirect
	github.com/oklog/ulid/v2 v2.1.1 // indirect
	github.com/opencontainers/go-digest v1.0.0 // indirect
	github.com/opencontainers/image-spec v1.1.0 // indirect
	github.com/opencontainers/runtime-spec v1.2.0 // indirect
	github.com/opencontainers/selinux v1.13.1 // indirect
	github.com/petermattis/goid v0.0.0-20240813172612-4fcff4a6cae7 // indirect
	github.com/pkg/errors v0.9.1 // indirect
	github.com/sasha-s/go-deadlock v0.3.5 // indirect
	github.com/sirupsen/logrus v1.9.3 // indirect
	go.opencensus.io v0.24.0 // indirect
	go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp v0.56.0 // indirect
	go.opentelemetry.io/otel v1.31.0 // indirect
	go.opentelemetry.io/otel/metric v1.31.0 // indirect
	go.opentelemetry.io/otel/trace v1.31.0 // indirect
	golang.org/x/net v0.42.0 // indirect
	golang.org/x/sync v0.17.0 // indirect
	golang.org/x/sys v0.34.0 // indirect
	golang.org/x/text v0.29.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20241021214115-324edc3d5d38 // indirect
	google.golang.org/grpc v1.68.1 // indirect
	google.golang.org/protobuf v1.35.2 // indirect
	naokiagents/service/shared/retry v0.0.0 // indirect
)

replace (
	naokiagents/service/adapters/authprovider/supabase => ../../adapters/authprovider/supabase
	naokiagents/service/adapters/container/kata => ../../adapters/container/kata
	naokiagents/service/adapters/container/mock => ../../adapters/container/mock
	naokiagents/service/adapters/gitworkspace/shell => ../../adapters/gitworkspace/shell
	naokiagents/service/adapters/httpapi/platform => ../../adapters/httpapi/platform
	naokiagents/service/adapters/installstatesigner/hmac => ../../adapters/installstatesigner/hmac
	naokiagents/service/adapters/jobqueue/postgresql => ../../adapters/jobqueue/postgresql
	naokiagents/service/adapters/llmclient/deepseek => ../../adapters/llmclient/deepseek
	naokiagents/service/adapters/llmclient/mock => ../../adapters/llmclient/mock
	naokiagents/service/adapters/repositories/accountrepository/postgresql => ../../adapters/repositories/accountrepository/postgresql
	naokiagents/service/adapters/repositories/organizationrepository/postgresql => ../../adapters/repositories/organizationrepository/postgresql
	naokiagents/service/adapters/repositories/projectrepository/postgresql => ../../adapters/repositories/projectrepository/postgresql
	naokiagents/service/adapters/repositories/ticketevaluationrepository/postgresql => ../../adapters/repositories/ticketevaluationrepository/postgresql
	naokiagents/service/adapters/repositories/ticketrepository/postgresql => ../../adapters/repositories/ticketrepository/postgresql
	naokiagents/service/adapters/repositories/tickettrackerrepository/postgresql => ../../adapters/repositories/tickettrackerrepository/postgresql
	naokiagents/service/adapters/repositories/vcsinstallationrepository/postgresql => ../../adapters/repositories/vcsinstallationrepository/postgresql
	naokiagents/service/adapters/repositories/vcsrepositorylinkrepository/postgresql => ../../adapters/repositories/vcsrepositorylinkrepository/postgresql
	naokiagents/service/adapters/repositories/vcsuseridentityrepository/postgresql => ../../adapters/repositories/vcsuseridentityrepository/postgresql
	naokiagents/service/adapters/txmanager/postgresql => ../../adapters/txmanager/postgresql
	naokiagents/service/adapters/vcsprovider/github => ../../adapters/vcsprovider/github
	naokiagents/service/adapters/workers => ../../adapters/workers
	naokiagents/service/core/application => ../../core/application
	naokiagents/service/core/domain => ../../core/domain
	naokiagents/service/core/ports => ../../core/ports
	naokiagents/service/infrastructure/postgresql => ../../infrastructure/postgresql
	naokiagents/service/shared/retry => ../../shared/retry
)
