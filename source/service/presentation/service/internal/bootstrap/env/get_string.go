package env

import (
	"os"
	"strings"
)

func GetString(name string) Variable[string] {
	value, exists := os.LookupEnv(name)
	if !exists || strings.TrimSpace(value) == "" {
		return Variable[string]{value: nil}
	}
	return Variable[string]{value: &value}
}
