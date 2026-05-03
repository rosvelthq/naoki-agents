// Package cloudwatch implements [output.Logger] by shipping structured log
// events to AWS CloudWatch Logs via the SDK v2 PutLogEvents API.
//
// Each log call queues a log event; a background goroutine flushes the queue
// every second (or when the batch reaches 10 000 events / 1 MiB). On flush
// failure the events are dropped and the error is logged to stderr — the
// adapter prioritises availability over durability.
//
// Sequence-token handling follows the CloudWatch requirement: the token from
// the previous PutLogEvents response is reused on the next call. A nil token
// (first call to the stream) is valid.
package cloudwatch

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs/types"

	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

const (
	maxBatchEvents = 10_000
	maxBatchBytes  = 1 << 20 // 1 MiB
	flushInterval  = time.Second
)

// cwClient is the narrow CloudWatch Logs surface the adapter uses.
type cwClient interface {
	PutLogEvents(ctx context.Context, in *cloudwatchlogs.PutLogEventsInput, opts ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.PutLogEventsOutput, error)
}

// shared holds the mutable state shared between a root Adapter and all
// children created via With. Only one flusher goroutine runs per root.
type shared struct {
	client cwClient
	group  string
	stream string

	mu        sync.Mutex
	queue     []types.InputLogEvent
	token     *string
	done      chan struct{}
	closeOnce sync.Once
}

func (s *shared) enqueue(ev types.InputLogEvent) {
	s.mu.Lock()
	s.queue = append(s.queue, ev)
	needFlush := len(s.queue) >= maxBatchEvents
	s.mu.Unlock()

	if needFlush {
		go s.flush()
	}
}

func (s *shared) flusher() {
	t := time.NewTicker(flushInterval)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			s.flush()
		case <-s.done:
			return
		}
	}
}

func (s *shared) flush() {
	s.mu.Lock()
	if len(s.queue) == 0 {
		s.mu.Unlock()
		return
	}
	batch := s.queue
	s.queue = nil
	tok := s.token
	s.mu.Unlock()

	in := &cloudwatchlogs.PutLogEventsInput{
		LogGroupName:  aws.String(s.group),
		LogStreamName: aws.String(s.stream),
		LogEvents:     batch,
		SequenceToken: tok,
	}
	out, err := s.client.PutLogEvents(context.Background(), in)
	if err != nil {
		fmt.Fprintf(os.Stderr, "cloudwatch: PutLogEvents failed: %v (dropped %d)\n", err, len(batch))
		return
	}
	s.mu.Lock()
	s.token = out.NextSequenceToken
	s.mu.Unlock()
}

func (s *shared) close() {
	s.closeOnce.Do(func() {
		close(s.done)
		s.flush()
	})
}

// Adapter ships log events to CloudWatch Logs. Construct via [New].
// All loggers derived via [With] share the same underlying queue and flusher.
type Adapter struct {
	sh   *shared
	mods []func(domainlog.Unknown) domainlog.Unknown
}

var _ output.Logger = (*Adapter)(nil)

// New creates an Adapter backed by client. group and stream name the
// target log group and stream (which must already exist).
func New(client cwClient, group, stream string) *Adapter {
	sh := &shared{
		client: client,
		group:  group,
		stream: stream,
		done:   make(chan struct{}),
	}
	go sh.flusher()
	return &Adapter{sh: sh}
}

// NewFromConfig constructs the underlying CloudWatch Logs client from an
// AWS config and passes it to [New].
func NewFromConfig(cfg aws.Config, group, stream string) *Adapter {
	return New(cloudwatchlogs.NewFromConfig(cfg), group, stream)
}

// Close flushes pending events and stops the background flusher.
// Safe to call more than once.
func (a *Adapter) Close() {
	a.sh.close()
}

// With returns a child logger with the modifier appended to the pile.
// The child shares the same queue and flusher as the root.
func (a *Adapter) With(mod func(domainlog.Unknown) domainlog.Unknown) output.Logger {
	child := &Adapter{sh: a.sh}
	child.mods = append(append([]func(domainlog.Unknown) domainlog.Unknown{}, a.mods...), mod)
	return child
}

func (a *Adapter) Log(wl domainlog.Writable) {
	entry := domainlog.Snapshot(domainlog.Apply(wl, a.mods))
	a.emit(&entry)
}

func (a *Adapter) emit(entry *domainlog.Entry) {
	ctx := entry.Context()
	body := make(map[string]any)
	for k, v := range ctx["fields"] {
		body[k] = v
	}
	body["msg"] = entry.Message()
	body["level"] = string(entry.Level())
	body["ts"] = time.Now().UTC().Format(time.RFC3339Nano)

	line, err := json.Marshal(body)
	if err != nil {
		return
	}

	a.sh.enqueue(types.InputLogEvent{
		Message:   aws.String(string(line)),
		Timestamp: aws.Int64(time.Now().UnixMilli()),
	})
}
