package log

// Unknown is the mutable log builder embedded by Info, Debug, Warn, and Error.
type Unknown struct {
	Context  map[string]map[string]any
	Tags     []string
	Severity Severity
	Message  string
}

func (Unknown) isWritableLog() {}

func (u Unknown) SetContext(namespace string, items map[string]any) Unknown {
	if u.Context == nil {
		u.Context = make(map[string]map[string]any)
	}
	u.Context[namespace] = items
	return u
}

func (u Unknown) PutContext(namespace string, callback func(items map[string]any) map[string]any) Unknown {
	if u.Context == nil {
		u.Context = make(map[string]map[string]any)
	}
	items := u.Context[namespace]
	if items == nil {
		items = make(map[string]any)
	}
	u.Context[namespace] = callback(items)
	return u
}
