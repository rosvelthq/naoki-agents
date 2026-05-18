package env

import (
	"os"
	"strconv"
	"strings"
)

func GetInt(name string) Variable[int] {
	value, exists := os.LookupEnv(name)
	if !exists {
		return Variable[int]{name: name}
	}
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return Variable[int]{name: name}
	}
	n, err := strconv.Atoi(trimmed)
	if err != nil || n < 1 {
		return Variable[int]{name: name, invalid: true}
	}
	return Variable[int]{name: name, value: &n}
}
