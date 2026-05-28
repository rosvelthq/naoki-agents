// Package tracing provides lightweight context-carried correlation fields for
// structured logging. It is application-layer only: fields are attached by use
// cases and handlers; adapters emit them via [LoggerFromContext].
//
// Two field groups are kept distinct so log sinks can route them separately:
//   - Labels (via [WithLabels]): low-cardinality indexed fields — "context", "phase".
//   - Body fields (via [WithFields]): high-cardinality free-form fields — "job_id",
//     "ticket_id", "environment_id", etc.
//
// Both are applied to the logger by [LoggerFromContext] via a single [output.Logger.With]
// modifier that places labels under the "labels" namespace and body fields under "fields".
package tracing

import (
	"context"

	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

type fieldsKey struct{}

type bundle struct {
	labels []any
	body   []any
}

// WithLabels attaches low-cardinality label key-value pairs (e.g. "context","job",
// "phase","claim") to ctx. Overwrites existing pairs with the same key — append
// only, caller controls ordering.
func WithLabels(ctx context.Context, kv ...any) context.Context {
	b := fromCtx(ctx)
	merged := append(append(make([]any, 0, len(b.labels)+len(kv)), b.labels...), kv...)
	return context.WithValue(ctx, fieldsKey{}, bundle{labels: merged, body: b.body})
}

// WithFields attaches high-cardinality body key-value pairs (e.g. "job_id",
// "ticket_id", "repo_key") to ctx.
func WithFields(ctx context.Context, kv ...any) context.Context {
	b := fromCtx(ctx)
	merged := append(append(make([]any, 0, len(b.body)+len(kv)), b.body...), kv...)
	return context.WithValue(ctx, fieldsKey{}, bundle{labels: b.labels, body: merged})
}

// Fields returns all attached key-value pairs — labels first, then body fields.
// The returned slice interleaves string keys and values exactly as passed to
// [WithLabels] / [WithFields], suitable for inspection in tests.
func Fields(ctx context.Context) []any {
	b := fromCtx(ctx)
	if len(b.labels) == 0 && len(b.body) == 0 {
		return nil
	}
	out := make([]any, 0, len(b.labels)+len(b.body))
	out = append(out, b.labels...)
	out = append(out, b.body...)
	return out
}

// LoggerFromContext returns base enriched with all fields stored in ctx via a
// single With modifier: labels → "labels" namespace, body → "fields" namespace.
// If ctx carries no tracing fields, base is returned unchanged.
func LoggerFromContext(ctx context.Context, base output.Logger) output.Logger {
	b := fromCtx(ctx)
	if len(b.labels) == 0 && len(b.body) == 0 {
		return base
	}
	labels := append([]any(nil), b.labels...)
	body := append([]any(nil), b.body...)
	return base.With(func(u domainlog.Unknown) domainlog.Unknown {
		if len(labels) > 0 {
			u = u.PutContext("labels", func(m map[string]any) map[string]any {
				for i := 0; i+1 < len(labels); i += 2 {
					if k, ok := labels[i].(string); ok {
						m[k] = labels[i+1]
					}
				}
				return m
			})
		}
		if len(body) > 0 {
			u = u.PutContext("fields", func(m map[string]any) map[string]any {
				for i := 0; i+1 < len(body); i += 2 {
					if k, ok := body[i].(string); ok {
						m[k] = body[i+1]
					}
				}
				return m
			})
		}
		return u
	})
}

func fromCtx(ctx context.Context) bundle {
	if v, ok := ctx.Value(fieldsKey{}).(bundle); ok {
		return v
	}
	return bundle{}
}
