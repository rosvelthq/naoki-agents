package config

import (
	"os"
	"strings"
)

// AppvarsConfig is the reload gate for the in-memory dotenv overlay.
// Scalar loaders and the typed financial catalog live in Postgres, not here.
type AppvarsConfig struct {
	ReloadSecret string
}

func loadAppvars() AppvarsConfig {
	return AppvarsConfig{
		ReloadSecret: strings.TrimSpace(os.Getenv("INTERNAL__APPVARS__RELOAD_SECRET")),
	}
}
