package log

// Apply applies a slice of modifiers to the Unknown embedded in wl, returning
// a new Writable of the same concrete type.
func Apply(wl Writable, mods []func(Unknown) Unknown) Writable {
	if len(mods) == 0 {
		return wl
	}
	u := Unwrap(wl)
	u = apply(u, mods)
	return Rewrap(wl, u)
}

// Unwrap extracts the Unknown from a Writable.
func Unwrap(wl Writable) Unknown {
	switch v := wl.(type) {
	case Info:
		return v.Unknown
	case Debug:
		return v.Unknown
	case Warn:
		return v.Unknown
	case Error:
		return v.Unknown
	default:
		return Unknown{}
	}
}

// Rewrap returns a new Writable of the same concrete type as src, carrying u.
func Rewrap(src Writable, u Unknown) Writable {
	switch src.(type) {
	case Info:
		return Info{u}
	case Debug:
		return Debug{u}
	case Warn:
		return Warn{u}
	case Error:
		return Error{u}
	default:
		return Info{u}
	}
}

func GetLevel(wl Writable) Level {
	switch wl.(type) {
	case Info:
		return LevelInfo
	case Debug:
		return LevelDebug
	case Warn:
		return LevelWarn
	case Error:
		return LevelError
	default:
		return LevelInfo
	}
}
