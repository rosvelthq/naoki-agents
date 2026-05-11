package listuserinstallations

import "naokiagents/service/core/application/interfaces"

// Command asks for the installations the authenticated user can see on
// GitHub. UserID is the Naoki account id (for looking up the stored OAuth
// token). The result is re-queried from GitHub every time — per plan 07,
// listing is never cached server-side for authorisation.
type Command struct {
	interfaces.UseCaseBaseCommand
	UserID string
}
