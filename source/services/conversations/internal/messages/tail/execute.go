package tail

import (
	"context"
	"naokiagents/services/conversations"
)

type Port interface {
	Window(context.Context, conversations.Tail) ([]conversations.Message, error)
}
type UseCase struct{ port Port }

func New(p Port) *UseCase { return &UseCase{port: p} }
func (u *UseCase) Execute(ctx context.Context, q conversations.Tail) ([]conversations.Message, error) {
	window, err := u.port.Window(ctx, q)
	if err != nil || len(window) == 0 {
		return window, err
	}
	for l, r := 0, len(window)-1; l < r; l, r = l+1, r-1 {
		window[l], window[r] = window[r], window[l]
	}
	return window, nil
}
