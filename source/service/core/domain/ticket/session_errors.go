package ticket

import "errors"

var (
	ErrNotInteractive      = errors.New("ticket is not an interactive session")
	ErrBusy                = errors.New("interactive session busy")
	ErrNotMember           = errors.New("not a member of this session")
	ErrInvalidSession      = errors.New("invalid interactive session")
	ErrSessionAwaitingUser = errors.New("session is waiting for an ask_user answer")
	ErrInboundNotPending   = errors.New("session inbound is not pending")
	ErrInboundNotFound     = errors.New("session inbound not found")
)
