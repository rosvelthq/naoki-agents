package bootstrap

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	hatsuloop "naokiagents/service/adapters/agenticloop/hatsu"
	"naokiagents/service/adapters/authprovider/supabase"
	dockerruntime "naokiagents/service/adapters/container/docker"
	containermock "naokiagents/service/adapters/container/mock"
	shellworkspace "naokiagents/service/adapters/gitworkspace/shell"
	imagebuilderecs "naokiagents/service/adapters/imagebuilder/ecs"
	imagebuilderlocal "naokiagents/service/adapters/imagebuilder/localregistry"
	imagesmokerruntime "naokiagents/service/adapters/imagesmoker/runtime"
	statesigner "naokiagents/service/adapters/installstatesigner/hmac"
	jobqueuepg "naokiagents/service/adapters/jobqueue/postgresql"
	deepseekagent "naokiagents/service/adapters/llmagent/deepseek"
	deepseekllm "naokiagents/service/adapters/llmclient/deepseek"
	llmmock "naokiagents/service/adapters/llmclient/mock"
	ghblobreader "naokiagents/service/adapters/naokifileblobreader/github"
	yamlparser "naokiagents/service/adapters/naokifileparser/yaml"
	acctrepo "naokiagents/service/adapters/repositories/accountrepository/postgresql"
	inviterepo "naokiagents/service/adapters/repositories/invitetokenrepository/postgresql"
	naokifilevirtualsrepo "naokiagents/service/adapters/repositories/naokifilerepository/postgresql"
	orgrepo "naokiagents/service/adapters/repositories/organizationrepository/postgresql"
	orgrolerepo "naokiagents/service/adapters/repositories/orgrolerepository/postgresql"
	prjrolerepo "naokiagents/service/adapters/repositories/prjrolerepository/postgresql"
	projectenvrepo "naokiagents/service/adapters/repositories/projectenvrepository/postgresql"
	projectmemberrepo "naokiagents/service/adapters/repositories/projectmemberrepository/postgresql"
	projectrepo "naokiagents/service/adapters/repositories/projectrepository/postgresql"
	projectsecretvault "naokiagents/service/adapters/repositories/projectsecretvault/postgresql"
	repoimgrepo "naokiagents/service/adapters/repositories/repoimagebuildrepository/postgresql"
	tkteventrepo "naokiagents/service/adapters/repositories/ticketeventrepository/postgresql"
	ticketrepo "naokiagents/service/adapters/repositories/ticketrepository/postgresql"
	templaterepo "naokiagents/service/adapters/repositories/templaterepository/postgresql"
	trackerrepo "naokiagents/service/adapters/repositories/tickettrackerrepository/postgresql"
	installrepo "naokiagents/service/adapters/repositories/vcsinstallationrepository/postgresql"
	linkrepo "naokiagents/service/adapters/repositories/vcsrepositorylinkrepository/postgresql"
	reporepo "naokiagents/service/adapters/repositories/vcsrepositoryrepository/postgresql"
	identityrepo "naokiagents/service/adapters/repositories/vcsuseridentityrepository/postgresql"
	"naokiagents/service/adapters/emailsender/smtp"
	"naokiagents/service/adapters/permissionenforcer"
	pgtx "naokiagents/service/adapters/txmanager/postgresql"
	ghvcs "naokiagents/service/adapters/vcsprovider/github"
	pkgworkers "naokiagents/service/adapters/workers"
	codereviewworker "naokiagents/service/adapters/workers/codereview"
	decompositionworker "naokiagents/service/adapters/workers/decomposition"
	emailsender "naokiagents/service/adapters/workers/emailsender"
	evaluationworker "naokiagents/service/adapters/workers/evaluation"
	executionworker "naokiagents/service/adapters/workers/execution"
	naokifileevalworker "naokiagents/service/adapters/workers/naokifileevaluation"
	smokeorch "naokiagents/service/adapters/workers/naokifileevaluation/smokeorch"
	repoinitworker "naokiagents/service/adapters/workers/repositoryinitialization"
	listorganizations "naokiagents/service/core/application/usecases/organizations/list"
	createorganization "naokiagents/service/core/application/usecases/organizations/create"
	deleteorganization "naokiagents/service/core/application/usecases/organizations/delete"
	getorganization "naokiagents/service/core/application/usecases/organizations/get"
	updateorganization "naokiagents/service/core/application/usecases/organizations/update"
	acceptinvite "naokiagents/service/core/application/usecases/organizations/members/accept_invite"
	inviteorgmember "naokiagents/service/core/application/usecases/organizations/members/invite"
	listorgmembers "naokiagents/service/core/application/usecases/organizations/members/list"
	removeorgmember "naokiagents/service/core/application/usecases/organizations/members/remove"
	updateorgmember "naokiagents/service/core/application/usecases/organizations/members/update"
	listorgroles "naokiagents/service/core/application/usecases/organizations/roles/list"
	addprojectmember "naokiagents/service/core/application/usecases/projects/members/add"
	listprojectmembers "naokiagents/service/core/application/usecases/projects/members/list"
	removeprojectmember "naokiagents/service/core/application/usecases/projects/members/remove"
	updateprojectmember "naokiagents/service/core/application/usecases/projects/members/update"
	listprojectroles "naokiagents/service/core/application/usecases/projects/roles/list"
	loginaccount "naokiagents/service/core/application/usecases/identity/login"
	registeraccount "naokiagents/service/core/application/usecases/identity/register"
	sendotp "naokiagents/service/core/application/usecases/identity/sendotp"
	verifyotp "naokiagents/service/core/application/usecases/identity/verifyotp"
	cleanupworkspace "naokiagents/service/core/application/usecases/vcs/agentworkspace/cleanup"
	commitworkspace "naokiagents/service/core/application/usecases/vcs/agentworkspace/commit"
	prepareworkspace "naokiagents/service/core/application/usecases/vcs/agentworkspace/prepare"
	pushworkspace "naokiagents/service/core/application/usecases/vcs/agentworkspace/push"
	completeinstall "naokiagents/service/core/application/usecases/vcs/installations/complete"
	completeuseroauth "naokiagents/service/core/application/usecases/vcs/oauth/complete"
	initializerepo "naokiagents/service/core/application/usecases/vcs/repositories/initialize"
	linkrepository "naokiagents/service/core/application/usecases/vcs/repositories/link"
	listinstallationrepositories "naokiagents/service/core/application/usecases/vcs/repositories/list_installation"
	listrepositorylinks "naokiagents/service/core/application/usecases/vcs/repositories/list_links"
	listuserinstallations "naokiagents/service/core/application/usecases/vcs/installations/list"
	startinstall "naokiagents/service/core/application/usecases/vcs/installations/start"
	startuseroauth "naokiagents/service/core/application/usecases/vcs/oauth/start"
	installationevent "naokiagents/service/core/application/usecases/vcs/webhooks/installation"
	issuecommentevent "naokiagents/service/core/application/usecases/vcs/webhooks/issuecomment"
	pullrequestevent "naokiagents/service/core/application/usecases/vcs/webhooks/pullrequest"
	pullrequestreviewcommentevent "naokiagents/service/core/application/usecases/vcs/webhooks/prreviewcomment"
	pullrequestreviewevent "naokiagents/service/core/application/usecases/vcs/webhooks/prreview"
	pushevent "naokiagents/service/core/application/usecases/vcs/webhooks/push"
	"naokiagents/service/core/application/usecases/orchestrator/enqueue"
	listbyticket "naokiagents/service/core/application/usecases/orchestrator/listbyticket"
	buildimage "naokiagents/service/core/application/usecases/workspace/build_image"
	wsbootstrap "naokiagents/service/core/application/usecases/workspace/bootstrap"
	wsshellsteps "naokiagents/service/core/application/usecases/workspace/posix_shell_steps"
	resolverepofile "naokiagents/service/core/application/services/workspace"
	smokerepoimage "naokiagents/service/core/application/usecases/workspace/smoke_image"
	createproject "naokiagents/service/core/application/usecases/projects/create"
	orchestrationsvc "naokiagents/service/core/application/services/orchestration"
	declaredreqs "naokiagents/service/core/application/services/projects"
	deleteproject "naokiagents/service/core/application/usecases/projects/delete"
	adddirectives "naokiagents/service/core/application/usecases/projects/directives/add"
	listdirectives "naokiagents/service/core/application/usecases/projects/directives/list"
	removedirectives "naokiagents/service/core/application/usecases/projects/directives/remove"
	envsdelete "naokiagents/service/core/application/usecases/projects/envs/delete"
	envslist "naokiagents/service/core/application/usecases/projects/envs/list"
	envsupsert "naokiagents/service/core/application/usecases/projects/envs/upsert"
	getproject "naokiagents/service/core/application/usecases/projects/get"
	listprojects "naokiagents/service/core/application/usecases/projects/list"
	secretsdelete "naokiagents/service/core/application/usecases/projects/secrets/delete"
	secretslist "naokiagents/service/core/application/usecases/projects/secrets/list"
	secretsupsert "naokiagents/service/core/application/usecases/projects/secrets/upsert"
	evaluaterepouc "naokiagents/service/core/application/usecases/workspace/evaluate_repo"
	proposenaokifile "naokiagents/service/core/application/usecases/workspace/propose_naokifile"
	applycodereview "naokiagents/service/core/application/usecases/tickets/codereview/apply"
	processcodereview "naokiagents/service/core/application/usecases/tickets/codereview/process"
	publishcodereview "naokiagents/service/core/application/usecases/tickets/codereview/publish"
	createticket "naokiagents/service/core/application/usecases/tickets/create"
	applydecomposition "naokiagents/service/core/application/usecases/tickets/decomposition/apply"
	processdecomposition "naokiagents/service/core/application/usecases/tickets/decomposition/process"
	deleteticket "naokiagents/service/core/application/usecases/tickets/delete"
	applyevaluation "naokiagents/service/core/application/usecases/tickets/evaluation/apply"
	processevaluation "naokiagents/service/core/application/usecases/tickets/evaluation/process"
	publishevaluation "naokiagents/service/core/application/usecases/tickets/evaluation/publish"
	applyexecution "naokiagents/service/core/application/usecases/tickets/execution/apply"
	processexecution "naokiagents/service/core/application/usecases/tickets/execution/process"
	publishexecution "naokiagents/service/core/application/usecases/tickets/execution/publish"
	getticket "naokiagents/service/core/application/usecases/tickets/get"
	addlabel "naokiagents/service/core/application/usecases/tickets/labels/add"
	listlabels "naokiagents/service/core/application/usecases/tickets/labels/list"
	removelabel "naokiagents/service/core/application/usecases/tickets/labels/remove"
	listtickets "naokiagents/service/core/application/usecases/tickets/list"
	createmessage "naokiagents/service/core/application/usecases/tickets/messages/create"
	listmessages "naokiagents/service/core/application/usecases/tickets/messages/list"
	addrelation "naokiagents/service/core/application/usecases/tickets/relations/add"
	listrelations "naokiagents/service/core/application/usecases/tickets/relations/list"
	removerelation "naokiagents/service/core/application/usecases/tickets/relations/remove"
	createthread "naokiagents/service/core/application/usecases/tickets/threads/create"
	listthreads "naokiagents/service/core/application/usecases/tickets/threads/list"
	transitionticket "naokiagents/service/core/application/services/tickets"
	updateticket "naokiagents/service/core/application/usecases/tickets/update"
	deletetracker "naokiagents/service/core/application/usecases/tickets/trackers/delete"
	gettracker "naokiagents/service/core/application/usecases/tickets/trackers/get"
	listtrackers "naokiagents/service/core/application/usecases/tickets/trackers/list"
	"naokiagents/service/core/application/workers"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"

	_ "github.com/jackc/pgx/v5/stdlib"
)

type Config struct {
	Addr           string
	APIBaseURL                    string
	OrganizationInvitationCallback string
	SupabaseURL    string
	PublishableKey string
	SecretKey      string
	DatabaseURL    string

	// GitHub App (optional — required for install/webhook flows)
	GitHubAppID                     int64
	GitHubAppSlug                   string
	GitHubPrivateKeyPath            string
	GitHubWebhookSecret             string
	GitHubInstallStateSecret        string
	GitHubInstallSuccessRedirectURL string

	// GitHub OAuth (user) — optional, required for plan-07 endpoints.
	GitHubOAuthClientID     string
	GitHubOAuthClientSecret string
	GitHubOAuthRedirectURL  string
	GitHubOAuthScope        string
	GitHubOAuthStateSecret  string

	// Root directory for per-task git workspaces. Optional — when empty the
	// agent workspace use cases are not constructed.
	WorkspaceRoot string

	// ContainerRuntimeMode selects [output.ContainerRuntime] construction:
	// "docker", "mock", or empty (nil runtime).
	ContainerRuntimeMode string
	// GitHubPushQueueSize is the buffer for async push webhook dispatch (when webhooks are enabled).
	GitHubPushQueueSize int

	// JobsEnabled turns on the EVALUATION worker (plan 03). Requires a
	// configured ContainerRuntime, VCSRegistry, and DB — any missing
	// prerequisite disables the worker with a warning.
	JobsEnabled bool
	// EvalModel is the LLM model passed to the evaluation use case.
	EvalModel string
	// EvalImage overrides the evaluation container image. Default is a
	// small alpine release baked into [processevaluation.Config].
	EvalImage string
	// EvalWorkers is the number of goroutines dedicated to the
	// EVALUATION kind. Per-project mutual exclusion is enforced at the
	// queue (lock_key), so >1 is safe and useful across projects.
	// Default 1.
	EvalWorkers int

	// DecompositionModel is the LLM model passed to the DECOMPOSITION
	// use case. Empty falls back to EvalModel — same provider so
	// pricing/quotas stay coherent across the two phases.
	DecompositionModel string

	// DecompositionWorkers is the number of goroutines dedicated to the
	// DECOMPOSITION kind. Lock-key serialisation is per-project. Default 1.
	DecompositionWorkers int

	// ExecutionWorkers is the number of goroutines dedicated to the
	// EXECUTION kind. Per-project lock-key serialisation applies; >1 is
	// safe and useful across projects. Default 1.
	ExecutionWorkers int

	// CodeReviewWorkers is the number of goroutines dedicated to the
	// CODE_REVIEW kind. Default 2. Sourced from NAOKI_CODE_REVIEW_WORKERS.
	CodeReviewWorkers int

	// CodeReviewModel is the LLM model used by the code-review process
	// step. Empty falls back to EvalModel. Sourced from
	// NAOKI_CODE_REVIEW_MODEL.
	CodeReviewModel string

	// CodeReviewThreshold is the minimum score (inclusive) required for
	// an APPROVE verdict. Default 70. Sourced from
	// NAOKI_CODE_REVIEW_THRESHOLD.
	CodeReviewThreshold int

	// CodeReviewAutoMerge enables automatic squash-merge on APPROVE
	// verdict. Default false. Sourced from NAOKI_CODE_REVIEW_AUTO_MERGE.
	CodeReviewAutoMerge bool

	// ExecutionMaxTokens caps cumulative summed Usage.TotalTokens across
	// the agentic execution loop. Zero disables the cap
	// (NAOKI_EXECUTION_MAX_TOKENS=0); empty env defaults to 10M tokens.
	ExecutionMaxTokens int
	// ExecutionMaxIterations caps LLM round-trips per attempt
	// (NAOKI_EXECUTION_MAX_ITERATIONS, default 200).
	ExecutionMaxIterations int

	// Default off in dev, on in prod (NAOKI_JOB_REDRIVER_ENABLED).

	// LogSink: comma-separated NAOKI_LOG_SINK — stdout|stderr (ANSI, JSON in msg), postgres|pg, cloudwatch (stub).
	LogSink string
	// LogPgTable is the Postgres log table name (NAOKI_LOGGING_PG_TABLE).
	// Default "__logs".
	LogPgTable string
	// LogPgGroup analogues CloudWatch log group (NAOKI_LOGGING_PG_GROUP). Default naoki/service.
	LogPgGroup string
	// LogPgStream analogous log stream (NAOKI_LOGGING_PG_STREAM). Default dev.
	LogPgStream string
	// CloudWatchGroup is NAOKI_LOGGING_CW_GROUP. Reserved until LogSink=cloudwatch
	// wires adapters/logging/cloudwatch in BuildLogger (today LogSink ignores these).
	CloudWatchGroup string
	// CloudWatchStream is NAOKI_LOGGING_CW_STREAM — same caveat as CloudWatchGroup.
	CloudWatchStream string

	// SMTP settings for transactional email (optional). When SMTPHost is
	// empty, the EmailSender is left nil and invite links are returned in
	// the API response instead of being emailed.
	SMTPHost string
	SMTPPort int
	SMTPUser string
	SMTPPass string

	// ProjectSecretsKey is the pgcrypto symmetric key used by the
	// project_secrets vault (NAOKI_PROJECT_SECRETS_KEY). Empty disables
	// the vault and the runtime-config endpoints that depend on it.
	ProjectSecretsKey string
	// ProjectSecretsKeyID identifies the current key version
	// (NAOKI_PROJECT_SECRETS_KEY_ID, e.g. "v1"). Required when the key
	// is set.
	ProjectSecretsKeyID string

	// OCI registry endpoint for NAOKIFILE publish/pull parity (development
	// localhost registry or ECR). Same semantics in every environment.
	OCIRegistry string
	// OCIAdvertisedRegistry overrides the host embedded in ImageRef when using
	// localregistry — see NAOKI_OCI_ADVERTISED_HOST (.env.example).
	OCIAdvertisedRegistry string
	// OCIRepositoryPrefix is an optional logical prefix / namespace segment.
	OCIRepositoryPrefix string
	// ImageBuildImpl selects the [output.ImageBuilder] wiring (ECS stub vs
	// future localregistry). Empty defaults to ECS stub semantics.
	ImageBuildImpl string

	// HostedVCSProvider is the provider kind of the hosted installation
	// (e.g. "github"). Empty → no hosted mode.
	HostedVCSProvider string
	// HostedVCSInstallation is the installation RID of the GitHub App on
	// the Naoki/Rosvelt account. Empty → no hosted mode.
	HostedVCSInstallation string
}

type Dependencies struct {
	Config              Config
	DB                  *sql.DB
	AuthProvider        output.AuthProvider
	Organizations       output.OrganizationRepository
	Register            *registeraccount.UseCase
	Login               *loginaccount.UseCase
	ListMyOrganizations *listorganizations.UseCase
	SendOTP             *sendotp.UseCase
	VerifyOTP           *verifyotp.UseCase

	// Organization use cases
	CreateOrganization *createorganization.UseCase
	GetOrganization    *getorganization.UseCase
	UpdateOrganization *updateorganization.UseCase
	DeleteOrganization *deleteorganization.UseCase

	// Organization member use cases
	ListOrgMembers  *listorgmembers.UseCase
	InviteOrgMember *inviteorgmember.UseCase
	AcceptInvite    *acceptinvite.UseCase
	UpdateOrgMember *updateorgmember.UseCase
	RemoveOrgMember *removeorgmember.UseCase

	// Project member use cases
	ListProjectMembers  *listprojectmembers.UseCase
	AddProjectMember    *addprojectmember.UseCase
	UpdateProjectMember *updateprojectmember.UseCase
	RemoveProjectMember *removeprojectmember.UseCase

	// Role list use cases
	ListOrgRoles *listorgroles.UseCase
	ListPrjRoles *listprojectroles.UseCase

	// Email sender (nil when SMTP is not configured)
	EmailSender output.EmailSender

	// Permission enforcer
	PermissionEnforcer output.PermissionEnforcer

	// Ticket / Tracker repositories (for permission resolution in handlers)
	TicketTrackerRepo output.TicketTrackerRepository
	TicketRepo        output.TicketRepository

	// Project use cases
	CreateProject   *createproject.UseCase
	ListProjects    *listprojects.UseCase
	GetProject      *getproject.UseCase
	DeleteProject   *deleteproject.UseCase
	AddDirectives   *adddirectives.UseCase
	ListDirectives  *listdirectives.UseCase
	RemoveDirective *removedirectives.UseCase

	// Project runtime configuration (envs + secrets backing
	// WORKFLOWS.RUNTIME resolution at job start).
	ListEnvs             *envslist.UseCase
	UpsertEnv            *envsupsert.UseCase
	DeleteEnv            *envsdelete.UseCase
	ListSecrets          *secretslist.UseCase
	UpsertSecret         *secretsupsert.UseCase
	DeleteSecret         *secretsdelete.UseCase
	DeclaredRequirements declaredreqs.Service

	// Tracker use cases
	ListTrackers  *listtrackers.UseCase
	GetTracker    *gettracker.UseCase
	DeleteTracker *deletetracker.UseCase

	// Ticket use cases
	CreateTicket     *createticket.UseCase
	GetTicket        *getticket.UseCase
	ListTickets      *listtickets.UseCase
	UpdateTicket     *updateticket.UseCase
	DeleteTicket     *deleteticket.UseCase
	TransitionTicket transitionticket.Service

	// Ticket sub-resource use cases
	AddLabel       *addlabel.UseCase
	RemoveLabel    *removelabel.UseCase
	ListLabels     *listlabels.UseCase
	AddRelation    *addrelation.UseCase
	RemoveRelation *removerelation.UseCase
	ListRelations  *listrelations.UseCase
	CreateThread   *createthread.UseCase
	ListThreads    *listthreads.UseCase
	CreateMessage  *createmessage.UseCase
	ListMessages   *listmessages.UseCase

	// Integrations (optional — only when GitHub App is configured)
	StartGitHubInstall              *startinstall.UseCase
	CompleteGitHubInstall           *completeinstall.UseCase
	GitHubInstallSuccessRedirectURL string

	// Plan 07 — user OAuth + repo linking (optional; depends on OAuth env vars).
	StartGitHubUserOAuth         *startuseroauth.UseCase
	CompleteGitHubUserOAuth      *completeuseroauth.UseCase
	ListUserInstallations        *listuserinstallations.UseCase
	ListInstallationRepositories *listinstallationrepositories.UseCase
	LinkRepository               *linkrepository.UseCase
	ListRepositoryLinks          *listrepositorylinks.UseCase
	InitializeRepository         *initializerepo.UseCase
	Templates                    output.TemplateRepository
	GitHubOAuthRedirectURL       string

	// Webhook dispatch (optional — only when webhook secret is configured).
	// The non-installation use cases are no-ops today; business logic is
	// added by IP-195/196/198/190/187 without touching the dispatch layer.
	InstallationEvent             *installationevent.UseCase
	PullRequestEvent              *pullrequestevent.UseCase
	PullRequestReviewEvent        *pullrequestreviewevent.UseCase
	PullRequestReviewCommentEvent *pullrequestreviewcommentevent.UseCase
	IssueCommentEvent             *issuecommentevent.UseCase
	PushEvent                     *pushevent.UseCase

	// Agent git workspace primitives (optional — require both a VCS registry
	// and NAOKI_WORKSPACE_ROOT). All four are nil together or set together.
	PrepareWorkspace *prepareworkspace.UseCase
	CommitWorkspace  *commitworkspace.UseCase
	PushWorkspace    *pushworkspace.UseCase
	CleanupWorkspace *cleanupworkspace.UseCase

	// VCS (optional)
	VCSRegistry         output.VCSProviderRegistry
	GitHubWebhookSecret string

	// ContainerRuntime is optional — set when NAOKI_CONTAINER_RUNTIME is docker or mock.
	ContainerRuntime output.ContainerRuntime
	// GitHubPushInbox is the read side of the push queue; nil when webhooks are disabled.
	GitHubPushInbox <-chan pushevent.Command
	// DispatchGitHubPush enqueues a push for the background worker; nil when webhooks are disabled.
	DispatchGitHubPush func(context.Context, pushevent.Command) error

	// JobQueue is the queue adapter; non-nil whenever NAOKI_JOBS_ENABLED
	// is set and the DB is reachable.
	JobQueue output.JobQueue
	// ListJobsByTicket backs the `GET /v1/jobs?ticket_id=...` read
	// endpoint (plan 04 § Step 5). Nil when JobQueue is nil.
	ListJobsByTicket *listbyticket.UseCase
	// the job queue is available (independent of NAOKI_JOBS_ENABLED).
	// WorkerPool drains the job queue. Registered handlers determine
	// which kinds it serves. Non-nil only when NAOKI_JOBS_ENABLED is set
	// and every prerequisite is satisfied. main() is responsible for
	// calling WorkerPool.Run in a goroutine with a cancellable context.
	WorkerPool *pkgworkers.Pool

	// Reaper sweeps leaked evaluation containers + workspace dirs
	// (plan 04 § Step 4). Non-nil whenever the worker pool is running —
	// same prerequisites.
	Reaper *evaluationworker.Reaper

	// NAOKI_JOB_REDRIVER_ENABLED is set and the job queue is available.
}

func LoadConfig() Config {
	appID, _ := strconv.ParseInt(os.Getenv("GITHUB_APP_ID"), 10, 64)
	return Config{
		Addr:           normalizeTCPListenAddr(envOr("PRESENTATION_PORT", ":8080")),
		APIBaseURL:       envOr("API_BASE_URL", "http://127.0.0.1:8080"),
		OrganizationInvitationCallback: envOr("ORGANIZATION_INVITATION_CALLBACK", "http://localhost:5173/invites?token="),
		SupabaseURL:    envOr("SUPABASE_URL", "http://127.0.0.1:54321"),
		PublishableKey: os.Getenv("SUPABASE_PUBLISHABLE_KEY"),
		SecretKey:      os.Getenv("SUPABASE_SECRET_KEY"),
		DatabaseURL:    envOr("DATABASE_URL", "postgresql://postgres:postgres@127.0.0.1:54322/postgres"),

		GitHubAppID:                     appID,
		GitHubAppSlug:                   os.Getenv("GITHUB_APP_SLUG"),
		GitHubPrivateKeyPath:            os.Getenv("GITHUB_PRIVATE_KEY_PATH"),
		GitHubWebhookSecret:             os.Getenv("GITHUB_WEBHOOK_SECRET"),
		GitHubInstallStateSecret:        os.Getenv("GITHUB_INSTALL_STATE_SECRET"),
		GitHubInstallSuccessRedirectURL: os.Getenv("GITHUB_INSTALL_SUCCESS_REDIRECT_URL"),

		GitHubOAuthClientID:     os.Getenv("GITHUB_OAUTH_CLIENT_ID"),
		GitHubOAuthClientSecret: os.Getenv("GITHUB_OAUTH_CLIENT_SECRET"),
		GitHubOAuthRedirectURL:  os.Getenv("GITHUB_OAUTH_REDIRECT_URL"),
		GitHubOAuthScope:        envOr("GITHUB_OAUTH_SCOPE", "read:user"),
		GitHubOAuthStateSecret:  os.Getenv("GITHUB_OAUTH_STATE_SECRET"),

		// os.ExpandEnv lets the operator write ${HOME}/.naoki/workspaces in
		// .env without needing a shell-sourced loader to expand it.
		WorkspaceRoot: normalizeHostWorkspaceRoot(os.ExpandEnv(os.Getenv("NAOKI_WORKSPACE_ROOT"))),

		ContainerRuntimeMode: strings.TrimSpace(strings.ToLower(os.Getenv("NAOKI_CONTAINER_RUNTIME"))),
		GitHubPushQueueSize:  githubPushQueueSizeFromEnv(),

		JobsEnabled:        envBool("NAOKI_JOBS_ENABLED"),
		EvalModel:          envOr("NAOKI_EVAL_MODEL", "deepseek-v4-pro"),
		EvalImage:          os.Getenv("NAOKI_EVAL_IMAGE"),
		EvalWorkers:        envInt("NAOKI_EVAL_WORKERS", 3),

		DecompositionModel:   os.Getenv("NAOKI_DECOMPOSITION_MODEL"),
		DecompositionWorkers: envInt("NAOKI_DECOMPOSITION_WORKERS", 1),

		ExecutionWorkers:       envInt("NAOKI_EXECUTION_WORKERS", 1),
		ExecutionMaxTokens:     envExecutionMaxTokens(10_000_000),
		ExecutionMaxIterations: envInt("NAOKI_EXECUTION_MAX_ITERATIONS", 200),

		CodeReviewWorkers:   envInt("NAOKI_CODE_REVIEW_WORKERS", 2),
		CodeReviewModel:     os.Getenv("NAOKI_CODE_REVIEW_MODEL"),
		CodeReviewThreshold:  envInt("NAOKI_CODE_REVIEW_THRESHOLD", 70),
		CodeReviewAutoMerge:  envBool("NAOKI_CODE_REVIEW_AUTO_MERGE"),

		LogSink:          os.Getenv("NAOKI_LOG_SINK"),
		LogPgTable:       envOr("NAOKI_LOGGING_PG_TABLE", "__logs"),
		LogPgGroup:       os.Getenv("NAOKI_LOGGING_PG_GROUP"),
		LogPgStream:      os.Getenv("NAOKI_LOGGING_PG_STREAM"),
		CloudWatchGroup:  os.Getenv("NAOKI_LOGGING_CW_GROUP"),
		CloudWatchStream: os.Getenv("NAOKI_LOGGING_CW_STREAM"),

		SMTPHost:         os.Getenv("SMTP_HOST"),
		SMTPPort:         envInt("SMTP_PORT", 587),
		SMTPUser:         os.Getenv("SMTP_USER"),
		SMTPPass:         os.Getenv("SMTP_PASSWORD"),
		ProjectSecretsKey:   os.Getenv("NAOKI_PROJECT_SECRETS_KEY"),
		ProjectSecretsKeyID: envOr("NAOKI_PROJECT_SECRETS_KEY_ID", "v1"),

		OCIRegistry:           strings.TrimSpace(os.Getenv("NAOKI_OCI_REGISTRY")),
		OCIAdvertisedRegistry: strings.TrimSpace(os.Getenv("NAOKI_OCI_ADVERTISED_HOST")),
		OCIRepositoryPrefix:   strings.TrimSpace(os.Getenv("NAOKI_OCI_REPOSITORY_PREFIX")),
		ImageBuildImpl:        strings.TrimSpace(strings.ToLower(os.Getenv("NAOKI_IMAGE_BUILD_IMPL"))),

		HostedVCSProvider:     os.Getenv("HOSTED_VCS_PROVIDER"),
		HostedVCSInstallation: os.Getenv("HOSTED_VCS_INSTALLATION"),
	}
}

// normalizeHostWorkspaceRoot returns an absolute, clean workspace root so
// git clone destinations and Docker bind sources agree even when NAOKI_WORKSPACE_ROOT
// is relative or the API process cwd differs from the invoking shell.
func normalizeHostWorkspaceRoot(p string) string {
	p = strings.TrimSpace(filepath.Clean(p))
	if p == "" || p == "." {
		return ""
	}
	if filepath.IsAbs(p) {
		return p
	}
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

// envBool reports whether key is set to a truthy value ("1", "true", "yes",
// "on"). Any other value — including "0", "false", empty, whitespace — is
// false.
func envBool(key string) bool {
	switch strings.TrimSpace(strings.ToLower(os.Getenv(key))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// envBoolDefault is like envBool but returns def when the env var is unset
// or empty — useful for flags whose safe default is true.
func envBoolDefault(key string, def bool) bool {
	raw := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	if raw == "" {
		return def
	}
	switch raw {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func newImageBuilder(cfg Config) (output.ImageBuilder, error) {
	switch strings.TrimSpace(strings.ToLower(cfg.ImageBuildImpl)) {
	case "localregistry", "docker":
		host := normalizeOCIRegistryHost(cfg.OCIRegistry)
		if host == "" {
			return nil, fmt.Errorf("NAOKI_IMAGE_BUILD_IMPL=%q requires NAOKI_OCI_REGISTRY (host[:port])",
				cfg.ImageBuildImpl)
		}
		advHost := normalizeOCIRegistryHost(cfg.OCIAdvertisedRegistry)
		forcePlain := envBool("NAOKI_OCI_REGISTRY_PLAIN_HTTP")
		plain := forcePlain || ociRegistryPlainHTTP(host, false) || ociRegistryPlainHTTP(advHost, false)
		b, err := imagebuilderlocal.New(imagebuilderlocal.Config{
			RegistryHost:     host,
			AdvertisedHost:   advHost,
			RepositoryPrefix: cfg.OCIRepositoryPrefix,
			PlainHTTP:        plain,
		})
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(os.Stderr, "bootstrap: image builder wired impl=%s registry_host=%s advertised_host=%s repo_prefix=%s plain_http=%v\n",
			cfg.ImageBuildImpl, host, advHost, cfg.OCIRepositoryPrefix, plain)
		return b, nil
	default:
		fmt.Fprintln(os.Stderr, "bootstrap: image builder wired impl=ecs_stub")
		return imagebuilderecs.NewBuilder(), nil
	}
}

func usingLocalRegistry(cfg Config) bool {
	switch strings.TrimSpace(strings.ToLower(cfg.ImageBuildImpl)) {
	case "localregistry", "docker":
		return true
	default:
		return false
	}
}

func normalizeOCIRegistryHost(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "http://")
	s = strings.TrimPrefix(s, "https://")
	if i := strings.IndexByte(s, '/'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSuffix(strings.TrimSpace(s), "/")
}

func ociRegistryPlainHTTP(host string, forcePlain bool) bool {
	if forcePlain {
		return true
	}
	h := strings.Split(strings.TrimSpace(host), ":")[0]
	h = strings.ToLower(h)
	switch h {
	case "127.0.0.1", "localhost":
		return true
	default:
		return false
	}
}

func Bootstrap(cfg Config) (*Dependencies, error) {
	if cfg.PublishableKey == "" {
		return nil, fmt.Errorf("SUPABASE_PUBLISHABLE_KEY is required")
	}

	db, err := sql.Open("pgx", cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("ping database: %w", err)
	}

	logger := BuildLogger(cfg, db)

	containerRuntime, err := buildContainerRuntime(cfg)
	if err != nil {
		_ = db.Close()
		return nil, err
	}

	auth, err := supabase.New(supabase.Config{
		BaseURL: cfg.SupabaseURL,
		APIKey:  cfg.PublishableKey,
	})
	if err != nil {
		return nil, fmt.Errorf("init auth provider: %w", err)
	}

	// Infrastructure
	pg := postgresql.New(db)
	txMgr := pgtx.NewTxManager(pg)

	// Repositories
	accounts := acctrepo.NewRepository(pg)
	organizations := orgrepo.NewRepository(pg)
	orgRoles := orgrolerepo.NewRepository(pg)
	prjMembers := projectmemberrepo.NewRepository(pg)
	prjRoles := prjrolerepo.NewRepository(pg)
	inviteTokens := inviterepo.NewRepository(pg)
	projects := projectrepo.NewRepository(pg)
	trackers := trackerrepo.NewRepository(pg)
	tickets := ticketrepo.NewRepository(pg)
	installations := installrepo.NewRepository(pg)
	identities := identityrepo.NewRepository(pg)
	repos := reporepo.NewRepository(pg)
	repoLinks := linkrepo.NewRepository(pg)
	repoImageBuilds := repoimgrepo.NewRepository(pg)
	virtualsNaokifiles := naokifilevirtualsrepo.NewRepository(pg)
	tktEvents := tkteventrepo.NewRepository(pg)
	projectEnvs := projectenvrepo.NewRepository(pg)
	templates := templaterepo.NewRepository(pg)
	var projectSecrets output.ProjectSecretVault
	if cfg.ProjectSecretsKey != "" {
		v, err := projectsecretvault.New(pg, cfg.ProjectSecretsKey, cfg.ProjectSecretsKeyID)
		if err != nil {
			return nil, fmt.Errorf("init project secret vault: %w", err)
		}
		projectSecrets = v
	}
	naokifileParser := yamlparser.New()
	imageBuilder, err := newImageBuilder(cfg)
	if err != nil {
		return nil, err
	}

	// Job queue is just a DB table — construct unconditionally so producers
	// (link → enqueue NAOKIFILE_EVALUATION, ticket transition → enqueue
	// EVALUATION) work even when the worker pool is disabled. The pool
	// itself remains gated on NAOKI_JOBS_ENABLED + runtime prereqs below.
	jobQueueAll := jobqueuepg.NewRepository(pg)
	listJobsByTicketAll := listbyticket.NewUseCase(jobQueueAll)
	enqueueNaokifileEvalUC := orchestrationsvc.NewService(jobQueueAll)

	// Auth use cases
	register := registeraccount.NewUseCase(auth, txMgr, accounts, organizations)
	login := loginaccount.NewUseCase(auth, txMgr, accounts, organizations)
	sendOTP := sendotp.NewUseCase(auth)
	verifyOTP := verifyotp.NewUseCase(auth, txMgr, accounts, organizations)
	listMyOrgs := listorganizations.NewUseCase(organizations)

	// Organization use cases
	createOrg := createorganization.NewUseCase(organizations, txMgr)
	getOrg := getorganization.NewUseCase(organizations)
	updateOrg := updateorganization.NewUseCase(organizations)
	deleteOrg := deleteorganization.NewUseCase(organizations)

	// Email sender (optional — wired only when SMTP_HOST is set)
	var emailSender output.EmailSender
	if cfg.SMTPHost != "" {
		emailSender = smtp.NewSender(smtp.Config{
			Host: cfg.SMTPHost,
			Port: cfg.SMTPPort,
			User: cfg.SMTPUser,
			Pass: cfg.SMTPPass,
		})
	}

	// Organization member use cases
	listOrgMembers := listorgmembers.NewUseCase(organizations)
	var inviteQueue output.JobQueue
	if emailSender != nil {
		inviteQueue = jobQueueAll
	}
	inviteOrgMember := inviteorgmember.NewUseCase(organizations, orgRoles, inviteTokens, inviteQueue, txMgr, cfg.OrganizationInvitationCallback)
	acceptInvite := acceptinvite.NewUseCase(organizations, inviteTokens, txMgr)
	updateOrgMember := updateorgmember.NewUseCase(organizations)
	removeOrgMember := removeorgmember.NewUseCase(organizations, prjMembers, txMgr)

	// Project member use cases
	listPrjMembers := listprojectmembers.NewUseCase(prjMembers)
	addPrjMember := addprojectmember.NewUseCase(prjMembers, prjRoles, organizations, projects)
	updatePrjMember := updateprojectmember.NewUseCase(prjMembers, prjRoles)
	removePrjMember := removeprojectmember.NewUseCase(prjMembers)

	// Role list use cases
	listOrgRoles := listorgroles.NewUseCase(orgRoles)
	listPrjRoles := listprojectroles.NewUseCase(prjRoles)

	// Permission enforcer
	permEnforcer := permissionenforcer.New(organizations, orgRoles, projects, prjMembers, prjRoles)

	// Project use cases
	cp := createproject.NewUseCase(projects, trackers)
	lp := listprojects.NewUseCase(projects)
	gp := getproject.NewUseCase(projects)
	dp := deleteproject.NewUseCase(projects)
	ad := adddirectives.NewUseCase(projects)
	ld := listdirectives.NewUseCase(projects)
	rd := removedirectives.NewUseCase(projects)

	// Project runtime configuration use cases. The secrets trio is wired
	// only when a vault key is configured; the envs trio is always wired
	// (no encryption dependency).
	envsLs := envslist.NewUseCase(projects, projectEnvs)
	envsUp := envsupsert.NewUseCase(projects, projectEnvs)
	envsDel := envsdelete.NewUseCase(projects, projectEnvs)
	var (
		secretsLs  *secretslist.UseCase
		secretsUp  *secretsupsert.UseCase
		secretsDel *secretsdelete.UseCase
	)
	var declaredReqsUC declaredreqs.Service
	if projectSecrets != nil {
		secretsLs = secretslist.NewUseCase(projects, projectSecrets)
		secretsUp = secretsupsert.NewUseCase(projects, projectSecrets)
		secretsDel = secretsdelete.NewUseCase(projects, projectSecrets)
		declaredReqsUC = declaredreqs.NewService(projects, repoLinks, virtualsNaokifiles, naokifileParser, projectEnvs, projectSecrets)
	}

	// Tracker use cases
	lt := listtrackers.NewUseCase(projects, trackers)
	gt := gettracker.NewUseCase(trackers)
	dtr := deletetracker.NewUseCase(trackers)

	// Ticket use cases
	ct := createticket.NewUseCase(trackers, tickets)
	getT := getticket.NewUseCase(trackers, tickets)
	listT := listtickets.NewUseCase(trackers, tickets)
	updT := updateticket.NewUseCase(trackers, tickets)
	delT := deleteticket.NewUseCase(trackers, tickets)
	// transT is constructed below, after the jobs block, so it can capture
	// the enqueue use case when NAOKI_JOBS_ENABLED is on.
	var transT transitionticket.Service

	// Ticket sub-resource use cases
	al := addlabel.NewUseCase(trackers, tickets)
	rlb := removelabel.NewUseCase(trackers, tickets)
	ll := listlabels.NewUseCase(trackers, tickets)
	arl := addrelation.NewUseCase(trackers, tickets)
	rrl := removerelation.NewUseCase(tickets)
	lrl := listrelations.NewUseCase(trackers, tickets)
	cth := createthread.NewUseCase(trackers, tickets)
	lth := listthreads.NewUseCase(trackers, tickets)
	cm := createmessage.NewUseCase(tickets)
	lm := listmessages.NewUseCase(tickets)

	// VCS provider (optional — only if GitHub App is configured).
	// The same registry implements both VCSProviderRegistry (installation tokens
	// for product features) and VCSAppClient (App-level GET /app/installations
	// used by the install callback).
	var vcsRegistry output.VCSProviderRegistry
	var vcsAppClient output.VCSAppClient
	if cfg.GitHubAppID != 0 && cfg.GitHubPrivateKeyPath != "" {
		keyPEM, err := os.ReadFile(cfg.GitHubPrivateKeyPath)
		if err != nil {
			return nil, fmt.Errorf("read GitHub private key: %w", err)
		}
		reg, err := ghvcs.NewRegistry(ghvcs.Config{
			AppID:         cfg.GitHubAppID,
			PrivateKeyPEM: keyPEM,
			WebhookSecret: cfg.GitHubWebhookSecret,
		})
		if err != nil {
			return nil, fmt.Errorf("init GitHub VCS registry: %w", err)
		}
		vcsRegistry = reg
		vcsAppClient = reg
	}

	// Integrations: GitHub App install flow. Requires App credentials (for
	// GetInstallation), an HMAC secret (for state), and a slug (for the
	// install URL). All three must be present to enable.
	var startGH *startinstall.UseCase
	var completeGH *completeinstall.UseCase
	if vcsAppClient != nil && cfg.GitHubAppSlug != "" && cfg.GitHubInstallStateSecret != "" {
		signer, err := statesigner.New([]byte(cfg.GitHubInstallStateSecret))
		if err != nil {
			return nil, fmt.Errorf("init install state signer: %w", err)
		}
		startGH = startinstall.NewUseCase(startinstall.Config{AppSlug: cfg.GitHubAppSlug}, signer)
		completeGH = completeinstall.NewUseCase(signer, vcsAppClient, installations)
	}

	// Agent git workspace (plan 02). Needs both a live VCS registry (for
	// installation clone URLs) and a configured workspace root. Shell adapter
	// has no state of its own.
	var (
		prepareWS *prepareworkspace.UseCase
		commitWS  *commitworkspace.UseCase
		pushWS    *pushworkspace.UseCase
		cleanupWS *cleanupworkspace.UseCase
	)
	if vcsRegistry != nil && cfg.WorkspaceRoot != "" {
		gitShell := shellworkspace.New()
		prepareWS = prepareworkspace.NewUseCase(vcsRegistry, gitShell, cfg.WorkspaceRoot)
		commitWS = commitworkspace.NewUseCase(gitShell, cfg.WorkspaceRoot)
		pushWS = pushworkspace.NewUseCase(vcsRegistry, gitShell, cfg.WorkspaceRoot)
		cleanupWS = cleanupworkspace.NewUseCase(cfg.WorkspaceRoot)
	}

	// Webhook dispatch (plan 03). Wired whenever the webhook secret is set —
	// the signature check itself happens in the handler. installation_repositories
	// is acked in the handler with no DB writes (no cache to maintain).
	var (
		installEv          *installationevent.UseCase
		prEv               *pullrequestevent.UseCase
		prReviewEv         *pullrequestreviewevent.UseCase
		prReviewCommentEv  *pullrequestreviewcommentevent.UseCase
		issueCommentEv     *issuecommentevent.UseCase
		pushEv             *pushevent.UseCase
		gitHubPushInbox    <-chan pushevent.Command
		dispatchGitHubPush func(context.Context, pushevent.Command) error
	)
	if cfg.GitHubWebhookSecret != "" {
		pushQ, inbox := workers.NewGitHubPushQueue(cfg.GitHubPushQueueSize)
		gitHubPushInbox = inbox
		dispatchGitHubPush = pushQ.Dispatch
		installEv = installationevent.NewUseCase(installations)
		prEv = pullrequestevent.NewUseCase()
		prReviewEv = pullrequestreviewevent.NewUseCase()
		prReviewCommentEv = pullrequestreviewcommentevent.NewUseCase()
		issueCommentEv = issuecommentevent.NewUseCase()
		pushEv = pushevent.NewUseCase(pushQ, installations, repos, enqueueNaokifileEvalUC)
	}

	// Workers — the pool is constructed upfront so any worker whose
	// prereqs are met can register itself below. NewPool with no
	// handlers is a no-op at Run() time, so this is safe even when
	// every worker turns out to be ungated.
	jobQueue := output.JobQueue(jobQueueAll)
	listJobsByTicket := listJobsByTicketAll
	pool := pkgworkers.NewPool(jobQueue, pkgworkers.PoolConfig{}, logger)

	// Email sender worker — only when SMTP is configured
	if emailSender != nil {
		pool.Register(emailsender.New(emailSender), 1)
	}

	// Pick the LLM client once so the EVALUATION worker (when enabled)
	// and the NAOKIFILE_EVALUATION worker share the same configured
	// provider. DeepSeek when the key is present; mock otherwise.
	var llm output.LLMClient
	if dsCfg, ok := deepseekllm.ConfigFromEnv(); ok {
		ds, err := deepseekllm.New(dsCfg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "deepseek init failed, falling back to mock: %v\n", err)
			llm = llmmock.New()
		} else {
			llm = ds
		}
	} else {
		fmt.Fprintln(os.Stderr, "NAOKI_DEEPSEEK_API_KEY unset — using mock LLM")
		llm = llmmock.New()
	}

	// Plan IP-184/09 — NAOKIFILE_EVALUATION worker. Runs whenever a
	// VCS registry is configured: the agentic loop needs to read the
	// repo via the provider. Independent of NAOKI_JOBS_ENABLED, since
	// it has no container-runtime requirement.
	if vcsRegistry != nil {
		blobReader := ghblobreader.NewReader(vcsRegistry)
		resolveUC := resolverepofile.NewService(repos, blobReader, virtualsNaokifiles)
		buildImageUC := buildimage.NewUseCase(imageBuilder, logger)
		evaluateRepoUC := evaluaterepouc.NewUseCase(resolveUC, naokifileParser, buildImageUC, logger)
		proposeUC := proposenaokifile.NewUseCase(repos, vcsRegistry, llm, naokifileParser, cfg.EvalModel, logger)
		// Smoke orchestrator (plan 16). Active whenever a
		// ContainerRuntime is wired — the smoker is a generic adapter
		// on top of the runtime port, so it runs against whichever
		// backend is in play (docker for local, ECS in prod). When the
		// vault is missing, the resolver treats every declared secret
		// as unresolved and the orchestrator records the build as
		// "awaiting_configuration"; a NAOKIFILE with no declared
		// secrets smokes normally.
		var imageSmoker output.ImageSmoker
		if containerRuntime != nil && !envBool("NAOKI_SMOKE_DISABLED") {
			// os.TempDir() is the staging area for repo tarballs before
			// injection into the container's ephemeral workspace volume.
			netMode := output.NetworkMode(strings.ToLower(strings.TrimSpace(os.Getenv("NAOKI_SMOKE_NETWORK_MODE"))))
			if netMode == "" {
				netMode = output.NetworkBridge
			}
			imageSmoker = imagesmokerruntime.New(containerRuntime, os.TempDir(), netMode)
		}
		var smokeOrch naokifileevalworker.SmokeOrchestrator
		if imageSmoker != nil {
			if projectSecrets == nil {
				fmt.Fprintln(os.Stderr,
					"WARNING: smoke orchestrator wired without a project secret vault "+
						"(NAOKI_PROJECT_SECRETS_KEY unset) — NAOKIFILEs that declare "+
						"WORKFLOWS.RUNTIME.SECRETS will be recorded as awaiting_configuration "+
						"and skipped; declarations without secrets smoke normally.")
			}
			resolveRuntimeUC := declaredreqs.NewService(projects, repoLinks, virtualsNaokifiles, naokifileParser, projectEnvs, projectSecrets)
			smokeImageUC := smokerepoimage.NewUseCase(imageSmoker, repoImageBuilds, nil)
			smokeOrch = smokeorch.New(
				repos, repoLinks, vcsRegistry,
				projectEnvs, resolveRuntimeUC,
				repoImageBuilds, smokeImageUC, logger, nil,
			)
			if cfg.ContainerRuntimeMode == "docker" && cfg.OCIRegistry == "" && !usingLocalRegistry(cfg) {
				fmt.Fprintln(os.Stderr,
					"WARNING: docker smoke is wired but NAOKI_OCI_REGISTRY is unset — builds still use "+
						"the ECS stub (digest without registry); container pulls will fail until "+
						"a real publisher backs ImageRef.")
			}
		}
		var evalHandler *naokifileevalworker.Handler
		if smokeOrch != nil {
			evalHandler = naokifileevalworker.NewWithSmoke(
				evaluateRepoUC, proposeUC, naokifileParser,
				virtualsNaokifiles, repoImageBuilds,
				smokeOrch, naokifileevalworker.Config{},
			)
		} else {
			evalHandler = naokifileevalworker.New(
				evaluateRepoUC, proposeUC, naokifileParser,
				virtualsNaokifiles, repoImageBuilds,
				naokifileevalworker.Config{},
			)
		}
		evalHandler.WithLogger(logger)
		// Wire the container-based agent loop when both a runtime and an LLM
		// agent are available. The agent explores the cloned repo with tools
		// (naokifile_write, naokifile_edit, done) instead of the single-shot
		// propose_naokifile path.
		if containerRuntime != nil {
			var naokifileAgent output.LLMAgent
			if dsCfg, ok := deepseekagent.ConfigFromEnv(); ok {
				if ag, err := deepseekagent.New(dsCfg); err == nil {
					naokifileAgent = ag
				}
			}
			if naokifileAgent != nil {
				evalHandler.WithAgentLoop(
					containerRuntime, repos, vcsRegistry,
					virtualsNaokifiles, naokifileAgent,
					cfg.EvalModel, "",
				)
			}

			// REPOSITORY_INITIALIZATION worker — mechanical scaffolding
			// (no AI): boots a container, runs installation_steps + SETUP,
			// writes .naoki/NAOKIFILE, and pushes the initialized repo.
			bootUC := wsbootstrap.NewUseCase(containerRuntime)
			shellUC := wsshellsteps.NewUseCase(containerRuntime)
			repoInitH := repoinitworker.New(
				templates, installations, vcsRegistry,
				naokifileParser, buildImageUC,
				bootUC, shellUC,
				containerRuntime,
				repos, repoLinks, txMgr,
				repoinitworker.Config{},
				logger,
			)
			pool.Register(repoInitH, 1)
		}
		pool.Register(evalHandler, 5)
	}

	// Plan 03 — EVALUATION worker. All prerequisites must be present; any
	// missing input disables the worker with a warning and leaves the rest
	// of the service running (so the API + UI still work on machines
	// without containerd).
	var (
		enqueueEvalUC *enqueue.UseCase
		reaperW       *evaluationworker.Reaper
	)

	if cfg.JobsEnabled {
		reasons := missingJobPrereqs(cfg, containerRuntime, vcsRegistry)
		if len(reasons) > 0 {
			fmt.Fprintf(os.Stderr, "evaluation worker disabled: %s\n", strings.Join(reasons, "; "))
		} else {
			enqueueEvalUC = enqueue.NewUseCase(tickets, trackers, repoLinks, jobQueue, enqueue.Config{})
			evalUC := processevaluation.NewUseCase(
				containerRuntime,
				vcsRegistry,
				llm,
				tickets,
				trackers,
				repoLinks,
				installations,
				processevaluation.Config{
					EvalImage: cfg.EvalImage,
					EvalModel: cfg.EvalModel,
				},
			)
			publishUC := publishevaluation.NewUseCase(tickets)
			applyUC := applyevaluation.NewUseCase(tickets, tktEvents, jobQueue, applyevaluation.Config{})

			pool.Register(evaluationworker.New(evalUC, applyUC, publishUC, tickets, trackers, repoLinks, repoImageBuilds).WithLogger(logger), cfg.EvalWorkers)
			reaperW = evaluationworker.NewReaper(containerRuntime, evaluationworker.ReaperConfig{}, nil)

			// DECOMPOSITION worker (Phase DD). Reuses the LLM client +
			// ticket / evaluation repos already wired above. No
			// container, no workspace — falls back to EvalModel when the
			// dedicated knob is empty so single-model deployments don't
			// have to set both.
			decompModel := cfg.DecompositionModel
			if decompModel == "" {
				decompModel = cfg.EvalModel
			}
			decompProcUC := processdecomposition.NewUseCase(
				llm, tickets,
				processdecomposition.Config{Model: decompModel},
			)
			decompApplyUC := applydecomposition.NewUseCase(
				tickets, trackers, repoLinks,
				tktEvents, jobQueue,
				applydecomposition.Config{},
			)
			pool.Register(
				decompositionworker.New(decompProcUC, decompApplyUC),
				cfg.DecompositionWorkers,
			)

			// EXECUTION worker (Phase EE/EG). Reuses the container
			// runtime, VCS registry, NAOKIFILE resolver, and runtime-env
			// resolver already wired above. Driven by the hatsu agentic
			// loop on top of the LLMAgent port (separate from the
			// single-turn LLMClient used by EVALUATION/DECOMPOSITION).
			//
			// The block is gated on a configured LLMAgent: without an
			// API key we skip wiring entirely rather than ship a
			// half-running worker that would tail-spin on every job.
			var llmAgent output.LLMAgent
			if dsCfg, ok := deepseekagent.ConfigFromEnv(); ok {
				ag, err := deepseekagent.New(dsCfg)
				if err != nil {
					fmt.Fprintf(os.Stderr,
						"deepseek llm agent init failed, EXECUTION worker disabled: %v\n", err)
				} else {
					llmAgent = ag
				}
			} else {
				fmt.Fprintln(os.Stderr,
					"NAOKI_DEEPSEEK_API_KEY unset — EXECUTION worker disabled (LLMAgent required)")
			}
			if llmAgent != nil {
				blobReader := ghblobreader.NewReader(vcsRegistry)
				resolveNFUC := resolverepofile.NewService(repos, blobReader, virtualsNaokifiles)
				resolveRTUC := declaredreqs.NewService(projects, repoLinks, virtualsNaokifiles, naokifileParser, projectEnvs, projectSecrets)

				execModel := cfg.EvalModel
				if v := strings.TrimSpace(os.Getenv("NAOKI_EXECUTION_MODEL")); v != "" {
					execModel = v
				}
				loop := hatsuloop.New(llmAgent, hatsuloop.Config{
					Model:         execModel,
					MaxTokens:     cfg.ExecutionMaxTokens,
					MaxIterations: cfg.ExecutionMaxIterations,
				}, logger)

				imgRefHost, imgRefRepo := executionImageRefBase(cfg)
				procExecUC := processexecution.NewUseCase(
					containerRuntime,
					vcsRegistry,
					tickets,
					trackers,
					repoLinks,
					installations,
					repoImageBuilds,
					resolveNFUC,
					naokifileParser,
					resolveRTUC,
					projectEnvs,
					loop,
					processexecution.Config{
						ImageRefHost: imgRefHost,
						ImageRefRepo: imgRefRepo,
					},
				)
				applyExecUC := applyexecution.NewUseCase(tickets, tktEvents)
				publishExecUC := publishexecution.NewUseCase(tickets, vcsRegistry, jobQueue)

				pool.Register(
					executionworker.New(procExecUC, applyExecUC, publishExecUC).WithLogger(logger),
					cfg.ExecutionWorkers,
				)

				// CODE_REVIEW worker. Requires LLMClient and VCS registry —
				// both are available here (LLM is the single-turn variant,
				// separate from the agent loop used by EXECUTION).
				if llm != nil && vcsRegistry != nil {
					crModel := cfg.CodeReviewModel
					if crModel == "" {
						crModel = cfg.EvalModel
					}
					procCRUC := processcodereview.NewUseCase(
						vcsRegistry, tickets, llm,
						processcodereview.Config{
							Model:     crModel,
							Threshold: cfg.CodeReviewThreshold,
						},
					)
					applyCRUC := applycodereview.NewUseCase(tickets, tktEvents, jobQueue)
					publishCRUC := publishcodereview.NewUseCase(tickets, vcsRegistry, cfg.CodeReviewAutoMerge)
					pool.Register(
						codereviewworker.New(procCRUC, applyCRUC, publishCRUC).WithLogger(logger),
						cfg.CodeReviewWorkers,
					)
				}
			}
		}
	}

	// Transition use case — built after the jobs block so it can capture
	// the enqueue use case + TxManager when jobs are enabled. When jobs
	// are disabled, enqueueEvalUC is nil and the transition runs
	// non-transactionally with no enqueue hook (the original behavior).
	transT = transitionticket.NewService(trackers, tickets, txMgr, enqueueEvalUC)

	// Plan 07 — GitHub OAuth (user). Separate secrets and client creds from
	// the App install flow; if any required env var is missing the whole
	// plan-07 surface stays disabled.
	var (
		startUserOAuth    *startuseroauth.UseCase
		completeUserOAuth *completeuseroauth.UseCase
		listUserInsts     *listuserinstallations.UseCase
		listInstRepos     *listinstallationrepositories.UseCase
		linkRepoUC        *linkrepository.UseCase
		listLinksUC       *listrepositorylinks.UseCase
	)
	if cfg.GitHubOAuthClientID != "" && cfg.GitHubOAuthClientSecret != "" &&
		cfg.GitHubOAuthRedirectURL != "" && cfg.GitHubOAuthStateSecret != "" {
		oauthSigner, err := statesigner.NewOAuth([]byte(cfg.GitHubOAuthStateSecret))
		if err != nil {
			return nil, fmt.Errorf("init oauth state signer: %w", err)
		}
		userClient, err := ghvcs.NewUserOAuthClient(ghvcs.UserOAuthConfig{
			ClientID:     cfg.GitHubOAuthClientID,
			ClientSecret: cfg.GitHubOAuthClientSecret,
			RedirectURL:  cfg.GitHubOAuthRedirectURL,
			Scope:        cfg.GitHubOAuthScope,
		}, nil)
		if err != nil {
			return nil, fmt.Errorf("init github user oauth client: %w", err)
		}
		startUserOAuth = startuseroauth.NewUseCase(userClient, oauthSigner)
		completeUserOAuth = completeuseroauth.NewUseCase(oauthSigner, userClient, identities)
		listUserInsts = listuserinstallations.NewUseCase(identities, userClient)
		listInstRepos = listinstallationrepositories.NewUseCase(identities, userClient)
		linkRepoUC = linkrepository.NewUseCase(identities, userClient, installations, projects, repos, repoLinks, txMgr, enqueueNaokifileEvalUC)
		listLinksUC = listrepositorylinks.NewUseCase(projects, repoLinks, installations)
	}

	// Repository initialization — wired whenever the VCS registry is available.
	var initializeRepoUC *initializerepo.UseCase
	if vcsRegistry != nil {
		hostedProv, _ := vcs.ParseProviderKind(cfg.HostedVCSProvider)
		initializeRepoUC = initializerepo.NewUseCase(
			projects, installations, templates,
			jobQueueAll,
			hostedProv, cfg.HostedVCSInstallation,
		)

		// Hosted installation find-or-create: auto-registers the Naoki
		// GitHub App installation at startup so the repository
		// initialization endpoint is ready without a manual install flow.
		if cfg.HostedVCSProvider != "" && cfg.HostedVCSInstallation != "" {
			prov, err := vcs.ParseProviderKind(cfg.HostedVCSProvider)
			if err != nil {
				fmt.Fprintf(os.Stderr,
					"bootstrap: invalid HOSTED_VCS_PROVIDER %q: %v\n",
					cfg.HostedVCSProvider, err)
			} else {
				resolved, err := resolveHostedInstallation(
					context.Background(), vcsAppClient, installations, prov,
					cfg.HostedVCSInstallation,
				)
				if err != nil {
					fmt.Fprintf(os.Stderr,
						"bootstrap: hosted installation unavailable: %v\n", err)
				} else {
					fmt.Fprintf(os.Stderr,
						"bootstrap: hosted installation ready provider=%s account=%s id=%s\n",
						resolved.Provider, resolved.AccountLogin, resolved.ID)
				}
			}
		}
	}

	return &Dependencies{
		Config:                          cfg,
		DB:                              db,
		AuthProvider:                    auth,
		Organizations:                   organizations,
		Register:                        register,
		SendOTP:                         sendOTP,
		VerifyOTP:                       verifyOTP,
		Login:                           login,
		ListMyOrganizations:             listMyOrgs,
		CreateOrganization:              createOrg,
		GetOrganization:                 getOrg,
		UpdateOrganization:              updateOrg,
		DeleteOrganization:              deleteOrg,
		ListOrgMembers:                  listOrgMembers,
		InviteOrgMember:                 inviteOrgMember,
		AcceptInvite:                    acceptInvite,
		UpdateOrgMember:                 updateOrgMember,
		RemoveOrgMember:                 removeOrgMember,
		ListProjectMembers:              listPrjMembers,
		AddProjectMember:                addPrjMember,
		UpdateProjectMember:             updatePrjMember,
		RemoveProjectMember:             removePrjMember,
		ListOrgRoles:                    listOrgRoles,
		ListPrjRoles:                    listPrjRoles,
		EmailSender:                     emailSender,
		PermissionEnforcer:              permEnforcer,
		TicketTrackerRepo:               trackers,
		TicketRepo:                      tickets,
		CreateProject:                   cp,
		ListProjects:                    lp,
		GetProject:                      gp,
		DeleteProject:                   dp,
		AddDirectives:                   ad,
		ListDirectives:                  ld,
		RemoveDirective:                 rd,
		ListEnvs:                        envsLs,
		UpsertEnv:                       envsUp,
		DeleteEnv:                       envsDel,
		ListSecrets:                     secretsLs,
		UpsertSecret:                    secretsUp,
		DeleteSecret:                    secretsDel,
		DeclaredRequirements:            declaredReqsUC,
		ListTrackers:                    lt,
		GetTracker:                      gt,
		DeleteTracker:                   dtr,
		CreateTicket:                    ct,
		GetTicket:                       getT,
		ListTickets:                     listT,
		UpdateTicket:                    updT,
		DeleteTicket:                    delT,
		TransitionTicket:                transT,
		AddLabel:                        al,
		RemoveLabel:                     rlb,
		ListLabels:                      ll,
		AddRelation:                     arl,
		RemoveRelation:                  rrl,
		ListRelations:                   lrl,
		CreateThread:                    cth,
		ListThreads:                     lth,
		CreateMessage:                   cm,
		ListMessages:                    lm,
		StartGitHubInstall:              startGH,
		CompleteGitHubInstall:           completeGH,
		GitHubInstallSuccessRedirectURL: cfg.GitHubInstallSuccessRedirectURL,
		StartGitHubUserOAuth:            startUserOAuth,
		CompleteGitHubUserOAuth:         completeUserOAuth,
		ListUserInstallations:           listUserInsts,
		ListInstallationRepositories:    listInstRepos,
		LinkRepository:                  linkRepoUC,
		ListRepositoryLinks:             listLinksUC,
		InitializeRepository:            initializeRepoUC,
		Templates:                       templates,
		GitHubOAuthRedirectURL:          cfg.GitHubOAuthRedirectURL,
		InstallationEvent:               installEv,
		PullRequestEvent:                prEv,
		PullRequestReviewEvent:          prReviewEv,
		PullRequestReviewCommentEvent:   prReviewCommentEv,
		IssueCommentEvent:               issueCommentEv,
		PushEvent:                       pushEv,
		PrepareWorkspace:                prepareWS,
		CommitWorkspace:                 commitWS,
		PushWorkspace:                   pushWS,
		CleanupWorkspace:                cleanupWS,
		VCSRegistry:                     vcsRegistry,
		GitHubWebhookSecret:             cfg.GitHubWebhookSecret,
		ContainerRuntime:                containerRuntime,
		GitHubPushInbox:                 gitHubPushInbox,
		DispatchGitHubPush:              dispatchGitHubPush,
		JobQueue:                        jobQueue,
		ListJobsByTicket:                listJobsByTicket,
		WorkerPool:                      pool,
		Reaper:                          reaperW,
	}, nil
}

// executionImageRefBase returns the host + repo path the local-registry
// builder uses to publish repo images, so the EXECUTION worker can
// reconstruct a fully-qualified ImageRef from the digest stored in
// `repo_image_builds`. Returns ("", "") for ECS / unset, where the
// digest already encodes a registry.
func executionImageRefBase(cfg Config) (host, repo string) {
	if !usingLocalRegistry(cfg) {
		return "", ""
	}
	host = normalizeOCIRegistryHost(cfg.OCIAdvertisedRegistry)
	if host == "" {
		host = normalizeOCIRegistryHost(cfg.OCIRegistry)
	}
	if host == "" {
		return "", ""
	}
	prefix := strings.Trim(strings.TrimSpace(cfg.OCIRepositoryPrefix), "/")
	if prefix == "" {
		prefix = "naoki"
	}
	return host, prefix + "/naoki-build"
}

// missingJobPrereqs lists the configuration gaps that prevent the
// evaluation worker from running. Empty slice means "go".
func missingJobPrereqs(cfg Config, rt output.ContainerRuntime, reg output.VCSProviderRegistry) []string {
	var missing []string
	if rt == nil {
		missing = append(missing, "NAOKI_CONTAINER_RUNTIME is not set")
	}
	if reg == nil {
		missing = append(missing, "GitHub App credentials are not configured")
	}
	return missing
}

// resolveHostedInstallation looks up or creates the hosted installation row.
// On first start, it fetches verified metadata from the provider using the
// App's JWT, then upserts the row so it's available for repository creation.
func resolveHostedInstallation(
	ctx context.Context,
	appClient output.VCSAppClient,
	installations output.VCSInstallationRepository,
	provider vcs.ProviderKind,
	installationRID string,
) (*vcs.Installation, error) {
	inst, err := installations.GetByInstallationRID(ctx, provider, installationRID)
	if err != nil {
		return nil, fmt.Errorf("lookup hosted installation: %w", err)
	}
	if inst != nil {
		return inst, nil
	}

	ghInst, err := appClient.GetInstallation(ctx, installationRID)
	if err != nil {
		return nil, fmt.Errorf("fetch installation from provider: %w", err)
	}
	ghInst.Provider = provider
	if ghInst.Status == "" {
		ghInst.Status = vcs.InstallationStatusActive
	}

	if _, err := installations.Upsert(ctx, *ghInst); err != nil {
		return nil, fmt.Errorf("upsert hosted installation: %w", err)
	}

	// Re-read after upsert so the caller always sees canonical DB state.
	// On concurrent startup, the second goroutine's upsert is a no-op
	// update and this returns the row created by the first one.
	inst, err = installations.GetByInstallationRID(ctx, provider, installationRID)
	if err != nil {
		return nil, fmt.Errorf("re-read hosted installation: %w", err)
	}
	if inst == nil {
		return nil, fmt.Errorf("hosted installation %s disappeared after upsert", installationRID)
	}
	return inst, nil
}

// Close releases database and container runtime resources.
func (d *Dependencies) Close() error {
	var errs []error
	if d.ContainerRuntime != nil {
		if c, ok := d.ContainerRuntime.(interface{ Close() error }); ok {
			if err := c.Close(); err != nil {
				errs = append(errs, err)
			}
		}
	}
	if d.DB != nil {
		if err := d.DB.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func buildContainerRuntime(cfg Config) (output.ContainerRuntime, error) {
	switch cfg.ContainerRuntimeMode {
	case "":
		return nil, nil
	case "docker":
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		rt, err := dockerruntime.New(ctx, dockerruntime.Config{})
		if err != nil {
			return nil, fmt.Errorf("docker container runtime: %w", err)
		}
		return rt, nil
	case "mock":
		return &containermock.Runtime{}, nil
	default:
		return nil, fmt.Errorf("unsupported NAOKI_CONTAINER_RUNTIME %q (want docker, mock, or empty)", cfg.ContainerRuntimeMode)
	}
}

func githubPushQueueSizeFromEnv() int {
	v := strings.TrimSpace(os.Getenv("NAOKI_GITHUB_PUSH_QUEUE_SIZE"))
	if v == "" {
		return 64
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return 64
	}
	return n
}

// envInt reads key as an integer. Empty or invalid → fallback.
func envInt(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return fallback
	}
	return n
}

// envExecutionMaxTokens configures the execution loop cumulative token
// budget. Empty → defaultVal. "0" disables the cap entirely. Invalid
// negative values fall back to defaultVal.
func envExecutionMaxTokens(defaultVal int) int {
	v := strings.TrimSpace(os.Getenv("NAOKI_EXECUTION_MAX_TOKENS"))
	if v == "" {
		return defaultVal
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return defaultVal
	}
	if n == 0 {
		return 0
	}
	if n < 0 {
		return defaultVal
	}
	return n
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// normalizeTCPListenAddr ensures net.Listen("tcp", addr) receives a host:port.
// Env files often set PRESENTATION_PORT=8080; Go requires ":8080" (or "127.0.0.1:8080").
func normalizeTCPListenAddr(addr string) string {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return ":8080"
	}
	if strings.Contains(addr, ":") {
		return addr
	}
	if _, err := strconv.Atoi(addr); err == nil {
		return ":" + addr
	}
	return addr
}
