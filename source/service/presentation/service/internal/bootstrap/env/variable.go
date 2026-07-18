package env

type Variable[T any] struct {
	name    string
	value   *T
	invalid bool
	err     error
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
