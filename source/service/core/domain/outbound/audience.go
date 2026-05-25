package outbound

import "context"

// Audience is the resolved human targets for one Execute (emails only in core).
type Audience struct {
	Emails []string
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
