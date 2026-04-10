package main

import (
	"context"
	"fmt"
	"os"

	sqliteinternalissue "naokiagents/adapters/issuetracker/builtin/sqlite"
	"naokiagents/core/ports"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	cmd := os.Args[1]
	args := os.Args[2:]

	switch cmd {
	case "start":
		runStart(args)
	case "project":
		runProject(args)
	case "issue":
		runIssue(args)
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", cmd)
		printUsage()
		os.Exit(1)
	}
}

func runStart(args []string) {
	env := LoadEnv()
	logLevel := env.LogLevel
	if logLevel == "" {
		logLevel = "info"
	}
	logger := NewLogger(logLevel, "text")

	app, err := WireStart(env, logger)
	if err != nil {
		logger.Error("failed to initialize", ports.F("error", err.Error()))
		os.Exit(1)
	}

	if err := app.Run(); err != nil {
		logger.Error("fatal error", ports.F("error", err.Error()))
		os.Exit(1)
	}
}

func runIssue(args []string) {
	env := LoadEnv()
	logLevel := env.LogLevel
	if logLevel == "" {
		logLevel = "info"
	}
	logger := NewLogger(logLevel, "text")
	_, _, sqlDB, _, _, _, cleanup, err := WireProject(env)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer cleanup()

	repo := sqliteinternalissue.New(sqlDB)
	eventStore := sqliteinternalissue.NewEventStore(sqlDB)
	ictx := issueContext{repo: repo, eventStore: eventStore, logger: logger}

	ctx := context.Background()
	if cmdErr := runIssueCommand(ctx, ictx, args); cmdErr != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", cmdErr)
		os.Exit(1)
	}
}

func runProject(args []string) {
	env := LoadEnv()
	logLevel := env.LogLevel
	if logLevel == "" {
		logLevel = "info"
	}
	logger := NewLogger(logLevel, "text")
	accountID, account, sqlDB, registry, schemaStore, llm, cleanup, err := WireProject(env)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	defer cleanup()

	pctx := projectContext{
		env:         env,
		accountID:   accountID,
		userEmail:   account.Email,
		db:          sqlDB,
		schemaStore: schemaStore,
		llm:         llm,
		logger:      logger,
	}

	ctx := context.Background()
	if cmdErr := runProjectCommand(ctx, registry, pctx, args); cmdErr != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", cmdErr)
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println("Usage: naoki <command> [arguments]")
	fmt.Println()
	fmt.Println("Commands:")
	fmt.Println("  start      Start the worker (sync + issue processing)")
	fmt.Println("  project    Manage projects")
	fmt.Println("  issue      Manage issues")
}
