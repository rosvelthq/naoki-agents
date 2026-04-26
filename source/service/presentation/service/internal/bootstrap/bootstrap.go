package bootstrap

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"naokiagents/service/adapters/authprovider/supabase"
	kata "naokiagents/service/adapters/container/kata"
	containermock "naokiagents/service/adapters/container/mock"
	shellworkspace "naokiagents/service/adapters/gitworkspace/shell"
	jobqueuepg "naokiagents/service/adapters/jobqueue/postgresql"
	tevalrepo "naokiagents/service/adapters/repositories/ticketevaluationrepository/postgresql"
	deepseekllm "naokiagents/service/adapters/llmclient/deepseek"
	llmmock "naokiagents/service/adapters/llmclient/mock"
	statesigner "naokiagents/service/adapters/installstatesigner/hmac"
	acctrepo "naokiagents/service/adapters/repositories/accountrepository/postgresql"
	orgrepo "naokiagents/service/adapters/repositories/organizationrepository/postgresql"
	projectrepo "naokiagents/service/adapters/repositories/projectrepository/postgresql"
	ticketrepo "naokiagents/service/adapters/repositories/ticketrepository/postgresql"
	trackerrepo "naokiagents/service/adapters/repositories/tickettrackerrepository/postgresql"
	installrepo "naokiagents/service/adapters/repositories/vcsinstallationrepository/postgresql"
	linkrepo "naokiagents/service/adapters/repositories/vcsrepositorylinkrepository/postgresql"
	identityrepo "naokiagents/service/adapters/repositories/vcsuseridentityrepository/postgresql"
	pgtx "naokiagents/service/adapters/txmanager/postgresql"
	ghvcs "naokiagents/service/adapters/vcsprovider/github"
	listorganizations "naokiagents/service/core/application/usecases/accounts/listorganizations"
	loginaccount "naokiagents/service/core/application/usecases/accounts/login"
	registeraccount "naokiagents/service/core/application/usecases/accounts/register"
	sendotp "naokiagents/service/core/application/usecases/accounts/sendotp"
	verifyotp "naokiagents/service/core/application/usecases/accounts/verifyotp"
	cleanupworkspace "naokiagents/service/core/application/usecases/integrations/github/agentworkspace/cleanup"
	commitworkspace "naokiagents/service/core/application/usecases/integrations/github/agentworkspace/commit"
	prepareworkspace "naokiagents/service/core/application/usecases/integrations/github/agentworkspace/prepare"
	pushworkspace "naokiagents/service/core/application/usecases/integrations/github/agentworkspace/push"
	completeinstall "naokiagents/service/core/application/usecases/integrations/github/completeinstall"
	completeuseroauth "naokiagents/service/core/application/usecases/integrations/github/completeuseroauth"
	linkrepository "naokiagents/service/core/application/usecases/integrations/github/linkrepository"
	listinstallationrepositories "naokiagents/service/core/application/usecases/integrations/github/listinstallationrepositories"
	listrepositorylinks "naokiagents/service/core/application/usecases/integrations/github/listrepositorylinks"
	listuserinstallations "naokiagents/service/core/application/usecases/integrations/github/listuserinstallations"
	startinstall "naokiagents/service/core/application/usecases/integrations/github/startinstall"
	startuseroauth "naokiagents/service/core/application/usecases/integrations/github/startuseroauth"
	applyevaluation "naokiagents/service/core/application/usecases/tickets/evaluation/apply"
	"naokiagents/service/core/application/usecases/jobs/enqueue"
	listbyticket "naokiagents/service/core/application/usecases/jobs/listbyticket"
	processevaluation "naokiagents/service/core/application/usecases/tickets/evaluation/process"
	publishevaluation "naokiagents/service/core/application/usecases/tickets/evaluation/publish"
	installationevent "naokiagents/service/core/application/usecases/integrations/github/webhooks/installationevent"
	issuecommentevent "naokiagents/service/core/application/usecases/integrations/github/webhooks/issuecommentevent"
	pullrequestevent "naokiagents/service/core/application/usecases/integrations/github/webhooks/pullrequestevent"
	pullrequestreviewcommentevent "naokiagents/service/core/application/usecases/integrations/github/webhooks/pullrequestreviewcommentevent"
	pullrequestreviewevent "naokiagents/service/core/application/usecases/integrations/github/webhooks/pullrequestreviewevent"
	pushevent "naokiagents/service/core/application/usecases/integrations/github/webhooks/pushevent"
	createproject "naokiagents/service/core/application/usecases/projects/create"
	deleteproject "naokiagents/service/core/application/usecases/projects/delete"
	adddirectives "naokiagents/service/core/application/usecases/projects/directives/add"
	listdirectives "naokiagents/service/core/application/usecases/projects/directives/list"
	removedirectives "naokiagents/service/core/application/usecases/projects/directives/remove"
	getproject "naokiagents/service/core/application/usecases/projects/get"
	listprojects "naokiagents/service/core/application/usecases/projects/list"
	createticket "naokiagents/service/core/application/usecases/tickets/create"
	deleteticket "naokiagents/service/core/application/usecases/tickets/delete"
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
	transitionticket "naokiagents/service/core/application/usecases/tickets/transition"
	updateticket "naokiagents/service/core/application/usecases/tickets/update"
	deletetracker "naokiagents/service/core/application/usecases/trackers/delete"
	gettracker "naokiagents/service/core/application/usecases/trackers/get"
	listtrackers "naokiagents/service/core/application/usecases/trackers/list"
	"naokiagents/service/core/application/workers"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
	pkgworkers "naokiagents/service/adapters/workers"
	evaluationworker "naokiagents/service/adapters/workers/evaluation"

	_ "github.com/jackc/pgx/v5/stdlib"
)

type Config struct {
	Addr           string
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
	// "kata", "mock", or empty (nil runtime).
	ContainerRuntimeMode string
	// GitHubPushQueueSize is the buffer for async push webhook dispatch (when webhooks are enabled).
	GitHubPushQueueSize int

	// JobsEnabled turns on the EVALUATION worker (plan 03). Requires a
	// configured ContainerRuntime, VCSRegistry, WorkspaceRoot, and DB —
	// any missing prerequisite disables the worker with a warning.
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

	// Project use cases
	CreateProject   *createproject.UseCase
	ListProjects    *listprojects.UseCase
	GetProject      *getproject.UseCase
	DeleteProject   *deleteproject.UseCase
	AddDirectives   *adddirectives.UseCase
	ListDirectives  *listdirectives.UseCase
	RemoveDirective *removedirectives.UseCase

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
	TransitionTicket *transitionticket.UseCase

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

	// ContainerRuntime is optional — set when NAOKI_CONTAINER_RUNTIME is kata or mock.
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
	// WorkerPool drains the job queue. Registered handlers determine
	// which kinds it serves. Non-nil only when NAOKI_JOBS_ENABLED is set
	// and every prerequisite is satisfied. main() is responsible for
	// calling WorkerPool.Run in a goroutine with a cancellable context.
	WorkerPool *pkgworkers.Pool

	// Reaper sweeps leaked evaluation containers + workspace dirs
	// (plan 04 § Step 4). Non-nil whenever the worker pool is running —
	// same prerequisites.
	Reaper *evaluationworker.Reaper
}

func LoadConfig() Config {
	appID, _ := strconv.ParseInt(os.Getenv("GITHUB_APP_ID"), 10, 64)
	return Config{
		Addr:           normalizeTCPListenAddr(envOr("PRESENTATION_PORT", ":8080")),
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
		WorkspaceRoot: os.ExpandEnv(os.Getenv("NAOKI_WORKSPACE_ROOT")),

		ContainerRuntimeMode: strings.TrimSpace(strings.ToLower(os.Getenv("NAOKI_CONTAINER_RUNTIME"))),
		GitHubPushQueueSize:  githubPushQueueSizeFromEnv(),

		JobsEnabled: envBool("NAOKI_JOBS_ENABLED"),
		EvalModel:   envOr("NAOKI_EVAL_MODEL", "claude-sonnet-4-6"),
		EvalImage:   os.Getenv("NAOKI_EVAL_IMAGE"),
		EvalWorkers: envInt("NAOKI_EVAL_WORKERS", 1),
	}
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
	projects := projectrepo.NewRepository(pg)
	trackers := trackerrepo.NewRepository(pg)
	tickets := ticketrepo.NewRepository(pg)
	installations := installrepo.NewRepository(pg)
	identities := identityrepo.NewRepository(pg)
	repoLinks := linkrepo.NewRepository(pg)

	// Auth use cases
	register := registeraccount.NewUseCase(auth, txMgr, accounts, organizations)
	login := loginaccount.NewUseCase(auth, txMgr, accounts, organizations)
	sendOTP := sendotp.NewUseCase(auth)
	verifyOTP := verifyotp.NewUseCase(auth, txMgr, accounts, organizations)
	listMyOrgs := listorganizations.NewUseCase(organizations)

	// Project use cases
	cp := createproject.NewUseCase(projects, trackers)
	lp := listprojects.NewUseCase(projects)
	gp := getproject.NewUseCase(projects)
	dp := deleteproject.NewUseCase(projects)
	ad := adddirectives.NewUseCase(projects)
	ld := listdirectives.NewUseCase(projects)
	rd := removedirectives.NewUseCase(projects)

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
	var transT *transitionticket.UseCase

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
		pushEv = pushevent.NewUseCase(pushQ)
	}

	// Plan 03 — EVALUATION worker. All prerequisites must be present; any
	// missing input disables the worker with a warning and leaves the rest
	// of the service running (so the API + UI still work on machines
	// without containerd).
	var (
		jobQueue         output.JobQueue
		listJobsByTicket *listbyticket.UseCase
		enqueueEvalUC    *enqueue.UseCase
		pool             *pkgworkers.Pool
		reaperW          *evaluationworker.Reaper
	)
	if cfg.JobsEnabled {
		reasons := missingJobPrereqs(cfg, containerRuntime, vcsRegistry)
		if len(reasons) > 0 {
			fmt.Fprintf(os.Stderr, "evaluation worker disabled: %s\n", strings.Join(reasons, "; "))
		} else {
			jobQueue = jobqueuepg.NewRepository(pg)
			listJobsByTicket = listbyticket.NewUseCase(jobQueue)
			enqueueEvalUC = enqueue.NewUseCase(tickets, trackers, projects, repoLinks, jobQueue, enqueue.Config{})
			// Prefer DeepSeek when NAOKI_DEEPSEEK_API_KEY is set; fall
			// back to the mock so the service still boots for dev loops
			// without a real LLM account.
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
			evalUC := processevaluation.NewUseCase(
				containerRuntime,
				shellworkspace.New(),
				vcsRegistry,
				llm,
				tickets,
				trackers,
				projects,
				repoLinks,
				installations,
				processevaluation.Config{
					WorkspaceRoot: cfg.WorkspaceRoot,
					EvalImage:     cfg.EvalImage,
					EvalModel:     cfg.EvalModel,
				},
			)
			publishUC := publishevaluation.NewUseCase(tickets)
			ticketEvals := tevalrepo.NewRepository(pg)
			applyUC := applyevaluation.NewUseCase(tickets, ticketEvals, jobQueue, applyevaluation.Config{})

			pool = pkgworkers.NewPool(jobQueue, pkgworkers.PoolConfig{}, nil)
			pool.Register(evaluationworker.New(evalUC, applyUC, publishUC), cfg.EvalWorkers)
			reaperW = evaluationworker.NewReaper(containerRuntime, evaluationworker.ReaperConfig{WorkspaceRoot: cfg.WorkspaceRoot}, nil)
		}
	}

	// Transition use case — built after the jobs block so it can capture
	// the enqueue use case + TxManager when jobs are enabled. When jobs
	// are disabled, enqueueEvalUC is nil and the transition runs
	// non-transactionally with no enqueue hook (the original behavior).
	transT = transitionticket.NewUseCase(trackers, tickets, txMgr, enqueueEvalUC)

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
		linkRepoUC = linkrepository.NewUseCase(identities, userClient, installations, projects, repoLinks)
		listLinksUC = listrepositorylinks.NewUseCase(projects, repoLinks, installations)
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
		CreateProject:                   cp,
		ListProjects:                    lp,
		GetProject:                      gp,
		DeleteProject:                   dp,
		AddDirectives:                   ad,
		ListDirectives:                  ld,
		RemoveDirective:                 rd,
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
	if cfg.WorkspaceRoot == "" {
		missing = append(missing, "NAOKI_WORKSPACE_ROOT is not set")
	}
	return missing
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
	case "kata":
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		rt, err := kata.New(ctx, kata.Config{})
		if err != nil {
			return nil, fmt.Errorf("kata container runtime: %w", err)
		}
		return rt, nil
	case "mock":
		return &containermock.Runtime{}, nil
	default:
		return nil, fmt.Errorf("unsupported NAOKI_CONTAINER_RUNTIME %q (want kata, mock, or empty)", cfg.ContainerRuntimeMode)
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
