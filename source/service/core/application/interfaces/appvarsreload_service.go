package interfaces

import "context"

// AppvarsReloadService atomically validates and publishes one complete runtime revision.
type AppvarsReloadService interface {
	Reload(context.Context) error
}
