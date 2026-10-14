// Package postgres implements conversations over the migrated thread tables.
package postgres

import (
	"context"
	"database/sql"
	"naokiagents/services/conversations"
	"naokiagents/services/conversations/internal/lease"
	"naokiagents/services/conversations/internal/messages"
	messagesappend "naokiagents/services/conversations/internal/messages/append"
	"naokiagents/services/conversations/internal/messages/edit"
	messagespublish "naokiagents/services/conversations/internal/messages/publish"
	messagesredact "naokiagents/services/conversations/internal/messages/redact"
	messagesspawn "naokiagents/services/conversations/internal/messages/spawn"
	messagestail "naokiagents/services/conversations/internal/messages/tail"
	"naokiagents/services/conversations/internal/threads"
	threadscreate "naokiagents/services/conversations/internal/threads/create"
	threadsfork "naokiagents/services/conversations/internal/threads/fork"
	"naokiagents/services/conversations/internal/versionmarks"
)

func New(db *sql.DB) conversations.Conversations {
	return &service{
		threads: threads.New(db), messages: messages.New(db), create: threadscreate.New(threadscreate.NewPostgres(db)), fork: threadsfork.New(threadsfork.NewPostgres(db)), append: messagesappend.New(messagesappend.NewPostgres(db)), spawn: messagesspawn.New(messagesspawn.NewPostgres(db)), publish: messagespublish.New(messagespublish.NewPostgres(db)), tail: messagestail.New(messagestail.NewPostgres(db)), edit: edit.New(edit.NewPostgres(db)), redact: messagesredact.New(messagesredact.NewPostgres(db)), lease: lease.New(lease.NewPostgres(db)), versionMarks: versionmarks.New(db),
	}
}

type service struct {
	threads      *threads.Queries
	messages     *messages.Queries
	create       *threadscreate.UseCase
	fork         *threadsfork.UseCase
	append       *messagesappend.UseCase
	spawn        *messagesspawn.UseCase
	publish      *messagespublish.UseCase
	tail         *messagestail.UseCase
	edit         *edit.UseCase
	redact       *messagesredact.UseCase
	lease        *lease.UseCase
	versionMarks *versionmarks.Queries
}

func (s *service) CreateThread(ctx context.Context, c conversations.CreateThread) (conversations.Thread, error) {
	if err := c.Validate(); err != nil {
		return conversations.Thread{}, err
	}
	return s.create.Execute(ctx, c)
}
func (s *service) GetThread(ctx context.Context, q conversations.GetThread) (conversations.Thread, error) {
	if err := q.Validate(); err != nil {
		return conversations.Thread{}, err
	}
	return s.threads.Get(ctx, q)
}
func (s *service) ListThreads(ctx context.Context, q conversations.ListThreads) ([]conversations.Thread, error) {
	if err := q.Validate(); err != nil {
		return nil, err
	}
	return s.threads.List(ctx, q)
}
func (s *service) UpdateThread(ctx context.Context, c conversations.UpdateThread) (conversations.Thread, error) {
	if err := c.Validate(); err != nil {
		return conversations.Thread{}, err
	}
	return s.threads.Update(ctx, c)
}
func (s *service) ForkThread(ctx context.Context, c conversations.ForkThread) (conversations.Thread, error) {
	if err := c.Validate(); err != nil {
		return conversations.Thread{}, err
	}
	return s.fork.Execute(ctx, c)
}
func (s *service) Append(ctx context.Context, c conversations.Append) ([]conversations.Message, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	return s.append.Execute(ctx, c)
}
func (s *service) AppendSpawned(ctx context.Context, c conversations.AppendSpawned) (conversations.Message, error) {
	if err := c.Validate(); err != nil {
		return conversations.Message{}, err
	}
	return s.spawn.Execute(ctx, c)
}
func (s *service) LatestEvents(ctx context.Context, q conversations.LatestEvents) (map[string]conversations.Message, error) {
	if err := q.Validate(); err != nil {
		return nil, err
	}
	return s.messages.LatestEvents(ctx, q)
}
func (s *service) Publish(ctx context.Context, c conversations.Publish) ([]conversations.Message, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	return s.publish.Execute(ctx, c)
}
func (s *service) List(ctx context.Context, q conversations.List) (conversations.Page, error) {
	if err := q.Validate(); err != nil {
		return conversations.Page{}, err
	}
	return s.messages.List(ctx, q)
}
func (s *service) Tail(ctx context.Context, q conversations.Tail) ([]conversations.Message, error) {
	if err := q.Validate(); err != nil {
		return nil, err
	}
	return s.tail.Execute(ctx, q)
}
func (s *service) ThreadState(ctx context.Context, q conversations.GetThread) (conversations.ThreadState, error) {
	if err := q.Validate(); err != nil {
		return conversations.ThreadState{}, err
	}
	if _, err := s.threads.Get(ctx, q); err != nil {
		return conversations.ThreadState{}, err
	}
	return s.messages.State(ctx, q)
}
func (s *service) Queued(ctx context.Context, q conversations.Queued) ([]conversations.Message, error) {
	if err := q.Validate(); err != nil {
		return nil, err
	}
	return s.messages.Queued(ctx, q)
}
func (s *service) GetMessage(ctx context.Context, q conversations.GetMessage) (conversations.Message, error) {
	if err := q.Validate(); err != nil {
		return conversations.Message{}, err
	}
	return s.messages.Get(ctx, q)
}
func (s *service) ReplacePayload(ctx context.Context, c conversations.ReplacePayload) (conversations.Message, error) {
	if err := c.Validate(); err != nil {
		return conversations.Message{}, err
	}
	return s.messages.ReplacePayload(ctx, c)
}
func (s *service) EditUserMessage(ctx context.Context, c conversations.EditUserMessage) (conversations.Message, error) {
	if err := c.Validate(); err != nil {
		return conversations.Message{}, err
	}
	return s.edit.Edit(ctx, c)
}
func (s *service) DeleteUserMessage(ctx context.Context, c conversations.DeleteUserMessage) error {
	if err := c.Validate(); err != nil {
		return err
	}
	return s.edit.Delete(ctx, c)
}
func (s *service) Redact(ctx context.Context, c conversations.Redact) (int, error) {
	if err := c.Validate(); err != nil {
		return 0, err
	}
	return s.redact.Execute(ctx, c)
}
func (s *service) AcquireLease(ctx context.Context, c conversations.AcquireLease) (conversations.Lease, error) {
	if err := c.Validate(); err != nil {
		return conversations.Lease{}, err
	}
	return s.lease.Acquire(ctx, c)
}
func (s *service) TouchLease(ctx context.Context, c conversations.TouchLease) error {
	if err := c.Validate(); err != nil {
		return err
	}
	return s.lease.Touch(ctx, c)
}
func (s *service) ReleaseLease(ctx context.Context, c conversations.ReleaseLease) error {
	if err := c.Validate(); err != nil {
		return err
	}
	return s.lease.Release(ctx, c)
}
func (s *service) ListVersionMarks(ctx context.Context, q conversations.ListVersionMarks) ([]conversations.VersionMark, error) {
	if err := q.Validate(); err != nil {
		return nil, err
	}
	return s.versionMarks.List(ctx, q)
}
func (s *service) SetVersionMark(ctx context.Context, c conversations.SetVersionMark) (*conversations.VersionMark, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	return s.versionMarks.Set(ctx, c)
}
