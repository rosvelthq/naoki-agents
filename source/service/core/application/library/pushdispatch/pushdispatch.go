package pushdispatch

import (
	"context"
	"errors"
	"log"

	"naokiagents/service/core/application/usecases/vcs/webhooks/push"
	"naokiagents/service/core/ports/output"
)

// ErrPushQueueFull is returned when the buffered push queue cannot accept another event.
var ErrPushQueueFull = errors.New("github push dispatch queue is full")

// GitHubPushQueue is the write side of an in-memory push queue.
type GitHubPushQueue struct {
	ch chan pushevent.Command
}

// NewGitHubPushQueue returns a queue and the receive side for [StartPushWorker].
func NewGitHubPushQueue(buf int) (*GitHubPushQueue, <-chan pushevent.Command) {
	if buf < 1 {
		buf = 1
	}
	ch := make(chan pushevent.Command, buf)
	return &GitHubPushQueue{ch: ch}, ch
}

// Dispatch enqueues cmd or returns [ErrPushQueueFull] if the buffer is full.
func (q *GitHubPushQueue) Dispatch(ctx context.Context, cmd pushevent.Command) error {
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
// rt may be nil; real isolation work is added in later tickets.
func StartPushWorker(ctx context.Context, provider output.EnvironmentsProvider, ch <-chan pushevent.Command) {
	for {
		select {
		case <-ctx.Done():
			return
		case cmd, ok := <-ch:
			if !ok {
				return
			}
			handlePush(ctx, provider, cmd)
		}
	}
}

func handlePush(ctx context.Context, provider output.EnvironmentsProvider, cmd pushevent.Command) {
	if err := ctx.Err(); err != nil {
		return
	}
	_ = provider
	log.Printf("push worker: repo=%s ref=%s head=%s forced=%v delivery=%s",
		cmd.RepoFullName, cmd.Ref, cmd.HeadSHA, cmd.Forced, cmd.DeliveryID)
}
