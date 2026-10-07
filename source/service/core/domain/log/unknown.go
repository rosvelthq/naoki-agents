package log

import "maps"

// Unknown is the log builder embedded by Info, Debug, Warn, and Error.
//
// It is a value type, but Context holds maps, which Go copies by reference.
// SetContext and PutContext are therefore copy-on-write: they never write into
// the receiver's maps, so a Writable shared between goroutines or fanned out to
// several loggers cannot pick up another caller's fields.
type Unknown struct {
	Context  map[string]map[string]any
	Tags     []string
	Severity Severity
	Message  string
}

func (Unknown) isWritableLog() {}

func (u Unknown) SetContext(namespace string, items map[string]any) Unknown {
	u.Context = maps.Clone(u.Context)
	if u.Context == nil {
		u.Context = make(map[string]map[string]any, 1)
	}
	u.Context[namespace] = items
	return u
}

func (u Unknown) PutContext(namespace string, callback func(items map[string]any) map[string]any) Unknown {
	items := maps.Clone(u.Context[namespace])
	if items == nil {
		items = make(map[string]any)
	}
	return u.SetContext(namespace, callback(items))
}
