package env

import (
	"fmt"
	"strconv"
	"strings"
)

func GetInt(name string) Variable[int] {
	resolved := ResolveKey(name)
	value, exists := lookupEnv(name)
	if !exists {
		return Variable[int]{name: resolved}
	}
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return Variable[int]{name: resolved}
	}
	n, err := strconv.Atoi(trimmed)
	if err != nil {
		return Variable[int]{name: resolved, invalid: true}
	}
	return Variable[int]{name: resolved, value: &n}
}

// IntDefault returns def when unset. When set, the value must parse as int.
func (v Variable[int]) IntDefault(def int) (int, error) {
	if v.invalid {
		var zero int
		return zero, fmt.Errorf("environment variable %q must be an integer", v.name)
	}
	if v.value == nil {
		return def, nil
	}
	return *v.value, nil
}

// PositiveDefault returns def when unset. When set, the value must be positive.
func (v Variable[int]) PositiveDefault(def int) (int, error) {
	if v.invalid {
		var zero int
		return zero, fmt.Errorf("environment variable %q must be an integer", v.name)
	}
	if v.value == nil {
		return def, nil
	}
	s := fmt.Sprint(*v.value)
	if s == "0" || strings.HasPrefix(s, "-") {
		var zero int
		return zero, fmt.Errorf("environment variable %q must be a positive integer", v.name)
	}
	return *v.value, nil
}

// NonNegativeDefault returns def when unset. When set, the value must be >= 0.
func (v Variable[int]) NonNegativeDefault(def int) (int, error) {
	if v.invalid {
		var zero int
		return zero, fmt.Errorf("environment variable %q must be an integer", v.name)
	}
	if v.value == nil {
		return def, nil
	}
	if strings.HasPrefix(fmt.Sprint(*v.value), "-") {
		var zero int
		return zero, fmt.Errorf("environment variable %q must be a non-negative integer", v.name)
	}
	return *v.value, nil
}
