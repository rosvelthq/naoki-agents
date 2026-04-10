package main

import (
	"database/sql"
	"fmt"
	"os"

	"naokiagents/service/adapters/authprovider/supabase"
	acctrepo "naokiagents/service/adapters/repositories/accountrepository/postgresql"
	orgrepo "naokiagents/service/adapters/repositories/organizationrepository/postgresql"
	projectrepo "naokiagents/service/adapters/repositories/projectrepository/postgresql"
	pgtx "naokiagents/service/adapters/txmanager/postgresql"
	adddirectives "naokiagents/service/core/application/usecases/projects/directives/add"
	addisstrackers "naokiagents/service/core/application/usecases/projects/trackers/add"
	addrepositories "naokiagents/service/core/application/usecases/projects/repositories/add"
	createproject "naokiagents/service/core/application/usecases/projects/create"
	deleteproject "naokiagents/service/core/application/usecases/projects/delete"
	getproject "naokiagents/service/core/application/usecases/projects/get"
	listdirectives "naokiagents/service/core/application/usecases/projects/directives/list"
	listisstrackers "naokiagents/service/core/application/usecases/projects/trackers/list"
	listprojects "naokiagents/service/core/application/usecases/projects/list"
	listrepositories "naokiagents/service/core/application/usecases/projects/repositories/list"
	registeraccount "naokiagents/service/core/application/usecases/accounts/register"
	removedirectives "naokiagents/service/core/application/usecases/projects/directives/remove"
	removeisstrackers "naokiagents/service/core/application/usecases/projects/trackers/remove"
	removerepositories "naokiagents/service/core/application/usecases/projects/repositories/remove"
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
	Config       Config
	DB           *sql.DB
	AuthProvider output.AuthProvider
	Register     *registeraccount.UseCase

	// Project use cases
	CreateProject    *createproject.UseCase
	ListProjects     *listprojects.UseCase
	GetProject       *getproject.UseCase
	DeleteProject    *deleteproject.UseCase
	AddRepos         *addrepositories.UseCase
	ListRepos        *listrepositories.UseCase
	RemoveRepos      *removerepositories.UseCase
	AddTrackers      *addisstrackers.UseCase
	ListTrackers     *listisstrackers.UseCase
	RemoveTrackers   *removeisstrackers.UseCase
	AddDirectives    *adddirectives.UseCase
	ListDirectives   *listdirectives.UseCase
	RemoveDirectives *removedirectives.UseCase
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

	// Auth use cases
	register := registeraccount.NewUseCase(auth, txMgr, accounts, organizations)

	// Project use cases
	cp := createproject.NewUseCase(organizations, projects)
	lp := listprojects.NewUseCase(organizations, projects)
	gp := getproject.NewUseCase(organizations, projects)
	dp := deleteproject.NewUseCase(organizations, projects)
	ar := addrepositories.NewUseCase(projects, organizations)
	lr := listrepositories.NewUseCase(projects, organizations)
	rr := removerepositories.NewUseCase(projects, organizations)
	at := addisstrackers.NewUseCase(projects, organizations)
	lt := listisstrackers.NewUseCase(projects, organizations)
	rt := removeisstrackers.NewUseCase(projects, organizations)
	ad := adddirectives.NewUseCase(organizations, projects)
	ld := listdirectives.NewUseCase(organizations, projects)
	rd := removedirectives.NewUseCase(organizations, projects)

	return &Dependencies{
		Config:           cfg,
		DB:               db,
		AuthProvider:     auth,
		Register:         register,
		CreateProject:    cp,
		ListProjects:     lp,
		GetProject:       gp,
		DeleteProject:    dp,
		AddRepos:         ar,
		ListRepos:        lr,
		RemoveRepos:      rr,
		AddTrackers:      at,
		ListTrackers:     lt,
		RemoveTrackers:   rt,
		AddDirectives:    ad,
		ListDirectives:   ld,
		RemoveDirectives: rd,
	}, nil
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
