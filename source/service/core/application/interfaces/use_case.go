package interfaces

import "context"

// UseCaseBaseCommand must be embedded in every application command struct.
type UseCaseBaseCommand struct{}

func (UseCaseBaseCommand) isCommand() {}

// UseCaseCommand is satisfied only by structs that embed [UseCaseBaseCommand]; other
// packages cannot attach the marker method without embedding it.
type UseCaseCommand interface {
	isCommand()
}

// UseCaseBaseResult must be embedded in every application response struct.
type UseCaseBaseResult struct{}

func (UseCaseBaseResult) isResult() {}

// UseCaseResult is satisfied only by structs that embed [UseCaseBaseResult].
type UseCaseResult interface {
	isResult()
}

// UseCase is the standard application operation that accepts a command struct
// and returns a response struct.
type UseCase[Command UseCaseCommand, Result UseCaseResult] interface {
	Execute(ctx context.Context, cmd Command) (Result, error)
}
