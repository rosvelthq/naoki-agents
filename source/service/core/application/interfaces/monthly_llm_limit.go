package interfaces

import "context"

// MonthlyLLMLimitService checks an organization's completed usage against its
// current UTC-month LLM spending caps.
type MonthlyLLMLimitService interface {
	Check(context.Context, string) error
}
