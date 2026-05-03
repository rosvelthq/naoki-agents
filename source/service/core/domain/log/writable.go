package log

// Writable is the sealed interface for log value types.
type Writable interface {
	isWritableLog()
}

type Info struct{ Unknown }
type Debug struct{ Unknown }
type Warn struct{ Unknown }
type Error struct{ Unknown }

// New returns an Unknown with Message initialised — the starting point for
// a log builder chain.
func New(msg string) Unknown {
	return Unknown{Message: msg, Context: make(map[string]map[string]any)}
}

func NewInfo(msg string, mods ...func(Unknown) Unknown) Info   { return Info{apply(New(msg), mods)} }
func NewDebug(msg string, mods ...func(Unknown) Unknown) Debug { return Debug{apply(New(msg), mods)} }
func NewWarn(msg string, mods ...func(Unknown) Unknown) Warn   { return Warn{apply(New(msg), mods)} }
func NewError(msg string, mods ...func(Unknown) Unknown) Error { return Error{apply(New(msg), mods)} }

// Field returns a modifier that sets a single key-value under the "fields" namespace.
func Field(key string, value any) func(Unknown) Unknown {
	return func(u Unknown) Unknown {
		return u.PutContext("fields", func(m map[string]any) map[string]any {
			m[key] = value
			return m
		})
	}
}

// Fields returns a modifier that sets multiple key-values under the "fields" namespace.
// pairs must be alternating string keys and values.
func Fields(pairs ...any) func(Unknown) Unknown {
	return func(u Unknown) Unknown {
		return u.PutContext("fields", func(m map[string]any) map[string]any {
			for i := 0; i+1 < len(pairs); i += 2 {
				if k, ok := pairs[i].(string); ok {
					m[k] = pairs[i+1]
				}
			}
			return m
		})
	}
}

// Label returns a modifier that sets a single key-value under the "labels" namespace.
// Labels are low-cardinality indexed fields (e.g. "context", "phase") used by sinks
// to route or index log entries.
func Label(key, value string) func(Unknown) Unknown {
	return func(u Unknown) Unknown {
		return u.PutContext("labels", func(m map[string]any) map[string]any {
			m[key] = value
			return m
		})
	}
}

// Labels returns a modifier that sets multiple key-values under the "labels" namespace.
// pairs must be alternating string keys and string values.
func Labels(pairs ...any) func(Unknown) Unknown {
	return func(u Unknown) Unknown {
		return u.PutContext("labels", func(m map[string]any) map[string]any {
			for i := 0; i+1 < len(pairs); i += 2 {
				if k, ok := pairs[i].(string); ok {
					m[k] = pairs[i+1]
				}
			}
			return m
		})
	}
}

func apply(u Unknown, mods []func(Unknown) Unknown) Unknown {
	for _, mod := range mods {
		u = mod(u)
	}
	return u
}
