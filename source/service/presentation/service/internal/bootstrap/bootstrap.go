package bootstrap

import (
	"database/sql"
	"fmt"
	"os"

	"naokiagents/service/adapters/authprovider/supabase"
	acctrepo "naokiagents/service/adapters/repositories/accountrepository/postgresql"
	orgrepo "naokiagents/service/adapters/repositories/organizationrepository/postgresql"
	projectrepo "naokiagents/service/adapters/repositories/projectrepository/postgresql"
	ticketrepo "naokiagents/service/adapters/repositories/ticketrepository/postgresql"
	trackerrepo "naokiagents/service/adapters/repositories/tickettrackerrepository/postgresql"
	pgtx "naokiagents/service/adapters/txmanager/postgresql"
	loginaccount "naokiagents/service/core/application/usecases/accounts/login"
	registeraccount "naokiagents/service/core/application/usecases/accounts/register"
	createproject "naokiagents/service/core/application/usecases/projects/create"
	deleteproject "naokiagents/service/core/application/usecases/projects/delete"
	adddirectives "naokiagents/service/core/application/usecases/projects/directives/add"
	listdirectives "naokiagents/service/core/application/usecases/projects/directives/list"
	removedirectives "naokiagents/service/core/application/usecases/projects/directives/remove"
	getproject "naokiagents/service/core/application/usecases/projects/get"
	listprojects "naokiagents/service/core/application/usecases/projects/list"
	addrepositories "naokiagents/service/core/application/usecases/projects/repositories/add"
	listrepositories "naokiagents/service/core/application/usecases/projects/repositories/list"
	removerepositories "naokiagents/service/core/application/usecases/projects/repositories/remove"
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
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"

	_ "github.com/jackc/pgx/v5/stdlib"
)

type Config struct {
	Addr           string
	SupabaseURL    string
	PublishableKey string
	SecretKey      string
	DatabaseURL    string
}

type Dependencies struct {
	Config        Config
	DB            *sql.DB
	AuthProvider  output.AuthProvider
	Organizations output.OrganizationRepository
	Register      *registeraccount.UseCase
	Login         *loginaccount.UseCase

	// Project use cases
	CreateProject   *createproject.UseCase
	ListProjects    *listprojects.UseCase
	GetProject      *getproject.UseCase
	DeleteProject   *deleteproject.UseCase
	AddRepos        *addrepositories.UseCase
	ListRepos       *listrepositories.UseCase
	RemoveRepos     *removerepositories.UseCase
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
}

func LoadConfig() Config {
	return Config{
		Addr:           envOr("SERVICE_ADDR", ":8080"),
		SupabaseURL:    envOr("SUPABASE_URL", "http://127.0.0.1:54321"),
		PublishableKey: os.Getenv("SUPABASE_PUBLISHABLE_KEY"),
		SecretKey:      os.Getenv("SUPABASE_SECRET_KEY"),
		DatabaseURL:    envOr("DATABASE_URL", "postgresql://postgres:postgres@127.0.0.1:54322/postgres"),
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

	// Auth use cases
	register := registeraccount.NewUseCase(auth, txMgr, accounts, organizations)
	login := loginaccount.NewUseCase(auth, txMgr, accounts, organizations)

	// Project use cases
	cp := createproject.NewUseCase(projects, trackers)
	lp := listprojects.NewUseCase(projects)
	gp := getproject.NewUseCase(projects)
	dp := deleteproject.NewUseCase(projects)
	ar := addrepositories.NewUseCase(projects)
	lr := listrepositories.NewUseCase(projects)
	rr := removerepositories.NewUseCase(projects)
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
	transT := transitionticket.NewUseCase(trackers, tickets)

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

	return &Dependencies{
		Config:           cfg,
		DB:               db,
		AuthProvider:     auth,
		Organizations:    organizations,
		Register:         register,
		Login:            login,
		CreateProject:    cp,
		ListProjects:     lp,
		GetProject:       gp,
		DeleteProject:    dp,
		AddRepos:         ar,
		ListRepos:        lr,
		RemoveRepos:      rr,
		AddDirectives:    ad,
		ListDirectives:   ld,
		RemoveDirective:  rd,
		ListTrackers:     lt,
		GetTracker:       gt,
		DeleteTracker:    dtr,
		CreateTicket:     ct,
		GetTicket:        getT,
		ListTickets:      listT,
		UpdateTicket:     updT,
		DeleteTicket:     delT,
		TransitionTicket: transT,
		AddLabel:         al,
		RemoveLabel:      rlb,
		ListLabels:       ll,
		AddRelation:      arl,
		RemoveRelation:   rrl,
		ListRelations:    lrl,
		CreateThread:     cth,
		ListThreads:      lth,
		CreateMessage:    cm,
		ListMessages:     lm,
	}, nil
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
