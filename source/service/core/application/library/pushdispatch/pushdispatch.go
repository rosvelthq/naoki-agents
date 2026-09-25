package pushdispatch

import (
	"context"
	"errors"
	"log"

	"naokiagents/service/core/application/usecases/vcs/capabilities/webhooks/push"
)

// ErrPushQueueFull is returned when the buffered push queue cannot accept another event.
var ErrPushQueueFull = errors.New("github push dispatch queue is full")

// GitHubPushQueue is the write side of an in-memory push queue.
type GitHubPushQueue struct {
	ch chan push.Command
}

// NewGitHubPushQueue returns a queue and the receive side for [StartPushWorker].
func NewGitHubPushQueue(buf int) (*GitHubPushQueue, <-chan push.Command) {
	if buf < 1 {
		buf = 1
	}
	ch := make(chan push.Command, buf)
	return &GitHubPushQueue{ch: ch}, ch
}

// Dispatch enqueues cmd or returns [ErrPushQueueFull] if the buffer is full.
func (q *GitHubPushQueue) Dispatch(ctx context.Context, cmd push.Command) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case q.ch <- cmd:
		return nil
	default:
		return ErrPushQueueFull
	}
}

// StartPushWorker processes GitHub push commands until ctx is cancelled.
//
// It took a legacy driver it never used — the body was a literal `_ = provider` — held
// for isolation work that a later ticket would add. The parameter is gone rather than
// retyped: whatever that work needs, it will name then, and a dependency nothing calls
// is not a head start on it. It is the last thing in this library naming the driver.
func StartPushWorker(ctx context.Context, ch <-chan push.Command) {
	for {
		select {
		case <-ctx.Done():
			return
		case cmd, ok := <-ch:
			if !ok {
				return
			}
			handlePush(ctx, cmd)
		}
	}
}

func handlePush(ctx context.Context, cmd push.Command) {
	if err := ctx.Err(); err != nil {
		return
	}
	log.Printf("push worker: repo=%s ref=%s head=%s forced=%v delivery=%s",
		cmd.RepoFullName, cmd.Ref, cmd.HeadSHA, cmd.Forced, cmd.DeliveryID)
}
