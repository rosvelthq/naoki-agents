package env

import (
	"strings"
)

func GetString(name string) Variable[string] {
	value, exists := lookupEnv(name)
	if !exists || strings.TrimSpace(value) == "" {
		return Variable[string]{value: nil}
	}
	return Variable[string]{value: &value}
}
