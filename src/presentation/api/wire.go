package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"time"

	staticauth "naokiagents/adapters/auth/static"
	"naokiagents/adapters/llmclient/deepseek"
	sqliteregistry "naokiagents/adapters/projectregistry/sqlite"
	sqliteschemastore "naokiagents/adapters/schemastore/sqlite"
	"naokiagents/core/ports"
	sqliteinfra "naokiagents/infrastructure/sqlite"
)

const (
	defaultLLMBaseURL = "https://api.deepseek.com"
	defaultModel      = "deepseek-chat"
	defaultHeavyModel = "deepseek-reasoner"
	defaultLLMTimeout = 5 * time.Minute
	defaultMaxRetries = 3
)

func WireProject(env Env) (accountID string, account *ports.Account, sqlDB *sql.DB, registry ports.ProjectRegistry, schemaStore ports.SchemaStore, llm ports.LLMClient, cleanup func(), err error) {
	if err := os.MkdirAll(env.NaokiPath, 0o755); err != nil {
		return "", nil, nil, nil, nil, nil, nil, fmt.Errorf("create naoki path: %w", err)
	}

	db, err := sqliteinfra.Open(env.DBPath)
	if err != nil {
		return "", nil, nil, nil, nil, nil, nil, fmt.Errorf("open database: %w", err)
	}

	if err := sqliteinfra.Migrate(db.DB()); err != nil {
		db.Close()
		return "", nil, nil, nil, nil, nil, nil, fmt.Errorf("run migrations: %w", err)
	}

	acct, err := seedAccount(db)
	if err != nil {
		db.Close()
		return "", nil, nil, nil, nil, nil, nil, fmt.Errorf("seed account: %w", err)
	}

	reg := sqliteregistry.New(db.DB())
	ss := sqliteschemastore.New(db.DB())

	var llmClient ports.LLMClient
	if env.DeepSeekAPIKey != "" {
		llmClient = deepseek.New(deepseek.Config{
			APIKey:       env.DeepSeekAPIKey,
			BaseURL:      defaultLLMBaseURL,
			DefaultModel: defaultModel,
			Models: map[string]string{
				"light":  defaultModel,
				"medium": defaultModel,
				"heavy":  defaultHeavyModel,
			},
			Timeout:    defaultLLMTimeout,
			MaxRetries: defaultMaxRetries,
		})
	}

	return acct.ID, acct, db.DB(), reg, ss, llmClient, func() { db.Close() }, nil
}

func seedAccount(db *sqliteinfra.DB) (*ports.Account, error) {
	auth := staticauth.New()
	acct, err := auth.CurrentAccount(context.Background())
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err = db.DB().Exec(`
		INSERT INTO accounts (id, name, email, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (id) DO NOTHING`,
		acct.ID, acct.Name, acct.Email, now, now,
	)
	if err != nil {
		return nil, err
	}
	return acct, nil
}
