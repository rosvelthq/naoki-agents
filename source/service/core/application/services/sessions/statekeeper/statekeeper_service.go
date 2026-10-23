// Package statekeeper keeps where an interactive session stands. After every
// turn it asks a cheap model, once and without tools, to fold the turn into
// the previous state, and stores the answer as a state event on the session's
// CHAT thread (the newest wins; the older ones are its history). The summary
// also becomes the ticket description, and the title its name, while those
// are still the automatic ones nobody chose.
package statekeeper

import (
	"context"
	"fmt"
	"sync"
	"time"

	"naokiagents/service/core/application/interfaces"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/conversations"
)

// History is the part of the conversation the keeper reads and writes.
type History interface {
	LatestEvents(ctx context.Context, q conversations.LatestEvents) (map[string]conversations.Message, error)
	Append(ctx context.Context, cmd conversations.Append) ([]conversations.Message, error)
	List(ctx context.Context, q conversations.List) (conversations.Page, error)
	ThreadState(ctx context.Context, q conversations.GetThread) (conversations.ThreadState, error)
}

type service struct {
	completer interfaces.MeteredCompleter
	llm       output.LLMClient
	history   History
	tickets   output.TicketRepository
	model     string
	timeout   time.Duration
	log       output.Logger
	now       func() time.Time
	locks     *keyedLocks
	// done, when set (tests), is called after every scheduled run.
	done func(error)
}

var _ interfaces.SessionStateKeeperService = (*service)(nil)

// DefaultTimeout bounds one state update, model call included.
const DefaultTimeout = 60 * time.Second

// Deps wires the keeper. LLM, Completer, History and Tickets are required.
type Deps struct {
	Completer interfaces.MeteredCompleter
	LLM       output.LLMClient
	History   History
	Tickets   output.TicketRepository
	// Model is the keeper's own model (a cheap one); empty uses the turn's.
	Model   string
	Timeout time.Duration
	Logger  output.Logger
}

// NewService constructs the keeper. Panics when required deps are missing.
func NewService(d Deps) interfaces.SessionStateKeeperService {
	return newService(d)
}

func newService(d Deps) *service {
	if d.LLM == nil {
		panic("statekeeper: llm client is required")
	}
	if d.Completer == nil {
		panic("statekeeper: metered completer is required")
	}
	if d.History == nil {
		panic("statekeeper: conversation history is required")
	}
	if d.Tickets == nil {
		panic("statekeeper: ticket repository is required")
	}
	if d.Timeout <= 0 {
		d.Timeout = DefaultTimeout
	}
	if d.Logger == nil {
		d.Logger = output.Discard
	}
	return &service{
		completer: d.Completer,
		llm:       d.LLM,
		history:   d.History,
		tickets:   d.Tickets,
		model:     d.Model,
		timeout:   d.Timeout,
		log:       d.Logger,
		now:       time.Now,
		locks:     threadLocks,
	}
}

// threadLocks is shared by every keeper of the process: the service is built
// per request scope, while the order it protects spans the requests of one
// thread.
var threadLocks = &keyedLocks{}

// Keep runs the update in the background, detached from the turn's context
// (the turn is over; its client may be gone) and bounded by the timeout.
// Updates of one thread run one at a time and in order, so a fast next turn
// folds into this turn's state instead of racing it.
func (s *service) Keep(ctx context.Context, turn interfaces.SessionStateTurn) {
	if turn.OrganizationID == "" || turn.TicketID == "" || turn.ThreadID == "" {
		return
	}
	detached := context.WithoutCancel(ctx)
	ahead, release := s.locks.reserve(turn.ThreadID)
	go func() {
		var err error
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("statekeeper: panic: %v", r)
			}
			release()
			if err != nil {
				s.log.Log(domainlog.NewWarn("session state not updated", domainlog.Fields(
					"ticket_id", turn.TicketID, "thread_id", turn.ThreadID, "error", err.Error())))
			}
			if s.done != nil {
				s.done(err)
			}
		}()
		if ahead != nil {
			<-ahead
		}
		runCtx, cancel := context.WithTimeout(detached, s.timeout)
		defer cancel()
		err = s.keep(runCtx, turn)
	}()
}

// keyedLocks chains the runs of one key in arrival order: reserve (called
// synchronously in Keep) returns the channel of the run before, which closes
// when that run releases. A key is forgotten when its last run releases.
type keyedLocks struct {
	mu   sync.Mutex
	keys map[string]*chain
}

type chain struct {
	tail chan struct{}
	runs int
}

func (k *keyedLocks) reserve(key string) (ahead <-chan struct{}, release func()) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.keys == nil {
		k.keys = map[string]*chain{}
	}
	c := k.keys[key]
	if c == nil {
		c = &chain{}
		k.keys[key] = c
	}
	if c.tail != nil {
		ahead = c.tail
	}
	mine := make(chan struct{})
	c.tail = mine
	c.runs++
	var once sync.Once
	return ahead, func() {
		once.Do(func() {
			k.mu.Lock()
			defer k.mu.Unlock()
			close(mine)
			if c.runs--; c.runs == 0 {
				delete(k.keys, key)
			}
		})
	}
}
