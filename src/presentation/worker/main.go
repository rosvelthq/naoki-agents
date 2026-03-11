package main

import (
	"flag"
	"fmt"
	"os"

	"naokiagents/core/ports"
)

func main() {
	var configPath string
	flag.StringVar(&configPath, "config", "", "path to config file")
	flag.Parse()

	// Resolve config path: flag → env → default
	if configPath == "" {
		configPath = os.Getenv("NAOKI_CONFIG")
	}
	if configPath == "" {
		configPath = "./naoki.yaml"
	}

	cfg, err := LoadConfig(configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	logger := NewLogger(cfg.Logging)

	app, err := Wire(cfg, logger)
	if err != nil {
		logger.Error("failed to initialize", ports.F("error", err.Error()))
		os.Exit(1)
	}

	if err := app.Run(); err != nil {
		logger.Error("fatal error", ports.F("error", err.Error()))
		os.Exit(1)
	}
}
