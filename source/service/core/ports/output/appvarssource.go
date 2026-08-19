package output

import (
	"context"

	"naokiagents/service/core/domain/appvars"
)

// AppvarsSource loads one database-consistent runtime configuration revision.
type AppvarsSource interface {
	LoadAppvars(context.Context) (appvars.SnapshotData, error)
}
