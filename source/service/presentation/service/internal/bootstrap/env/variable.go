package env

import "fmt"

type Variable[T any] struct {
	name    string
	value   *T
	invalid bool
}

func (v Variable[T]) Value() *T {
	return v.value
}

func (v Variable[T]) Default(d T) T {
	if v.value == nil {
		return d
	}
	return *v.value
}

// PositiveDefault returns def when the variable is unset. When set, the value
// must be a positive integer; otherwise an error is returned.
func (v Variable[int]) PositiveDefault(def int) (int, error) {
	if v.invalid {
		var zero int
		return zero, fmt.Errorf("environment variable %q must be a positive integer", v.name)
	}
	if v.value == nil {
		return def, nil
	}
	return *v.value, nil
}
