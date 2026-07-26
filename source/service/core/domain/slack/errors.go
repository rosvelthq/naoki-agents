package slack

import "errors"

var (
	// ErrInvalidIntegration is returned when required fields are missing while
	// persisting or building a Slack integration.
	ErrInvalidIntegration = errors.New("invalid slack integration")

	// ErrNotConnected is returned when an operation needs a connected Slack
	// integration for an organization that has none.
	ErrNotConnected = errors.New("slack is not connected for this organization")

	// ErrOAuthExchange is returned when Slack's oauth.v2.access exchange fails or
	// returns an incomplete payload (no webhook URL / team).
	ErrOAuthExchange = errors.New("slack oauth exchange failed")
)
