package env

import (
	"fmt"
	"strconv"
	"strings"
)

func GetInt64(name string) Variable[int64] {
	resolved := ResolveKey(name)
	value, exists := lookupEnv(name)
	if !exists {
		return Variable[int64]{name: resolved}
	}
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return Variable[int64]{name: resolved}
	}
	n, err := strconv.ParseInt(trimmed, 10, 64)
	if err != nil {
		return Variable[int64]{name: resolved, invalid: true}
	}
	return Variable[int64]{name: resolved, value: &n}
}

// Int64Default returns def when unset. When set, the value must parse as int64.
func (v Variable[int64]) Int64Default(def int64) (int64, error) {
	if v.invalid {
		var zero int64
		return zero, fmt.Errorf("environment variable %q must be an integer", v.name)
	}
	if v.value == nil {
		return def, nil
	}
	return *v.value, nil
}
