package ports

import "context"

type Account struct {
	ID    string
	Name  string
	Email string
}

type AuthProvider interface {
	CurrentAccount(ctx context.Context) (*Account, error)
}
