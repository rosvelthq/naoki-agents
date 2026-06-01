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

// UseCaseBaseResponse must be embedded in every application response struct.
type UseCaseBaseResponse struct{}

func (UseCaseBaseResponse) isResponse() {}

// UseCaseResponse is satisfied only by structs that embed [UseCaseBaseResponse].
type UseCaseResponse interface {
	isResponse()
}

// UseCase is the standard application operation that accepts a command struct
// and returns a response struct.
type UseCase[Command UseCaseCommand, Response UseCaseResponse] interface {
	Execute(ctx context.Context, cmd Command) (Response, error)
}
