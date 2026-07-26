package outbound

import "context"

// Audience is the resolved delivery targets for one Execute. Each channel reads
// only the fields it understands: the email channel uses Emails; the Slack
// channel uses SlackWebhookURL. An empty field means "nothing to deliver here",
// and the corresponding channel no-ops.
type Audience struct {
	Emails []string
	// SlackWebhookURL is the connected organization's incoming-webhook URL, or
	// empty when the org has not connected Slack.
	SlackWebhookURL string
}

type audienceKey struct{}

// WithAudience attaches a resolved audience to ctx for outbound adapters.
func WithAudience(ctx context.Context, a Audience) context.Context {
	return context.WithValue(ctx, audienceKey{}, a)
}

// AudienceFromContext returns the audience set by the notifier composite.
func AudienceFromContext(ctx context.Context) (Audience, bool) {
	a, ok := ctx.Value(audienceKey{}).(Audience)
	return a, ok
}
