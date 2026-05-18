package env

import (
	"os"
	"strings"
)

func GetBool(name string) Variable[bool] {
	value, exists := os.LookupEnv(name)
	if !exists {
		return Variable[bool]{value: nil}
	}
	switch strings.TrimSpace(strings.ToLower(value)) {
	case "1", "true", "yes", "on":
		v := true
		return Variable[bool]{value: &v}
	}
	v := false
	return Variable[bool]{value: &v}
}
