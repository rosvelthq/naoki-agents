package pushevent

import "context"

// Dispatcher receives validated push webhook commands for asynchronous processing.
type Dispatcher interface {
	Dispatch(ctx context.Context, cmd Command) error
}
