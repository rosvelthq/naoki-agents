package postgresql

import (
	"fmt"
	"strings"
)

func uuidINPlaceholders(ids []string) (clause string, args []any) {
	if len(ids) == 0 {
		return "", nil
	}
	args = make([]any, len(ids))
	ph := make([]string, len(ids))
	for i, id := range ids {
		args[i] = id
		ph[i] = fmt.Sprintf("$%d", i+1)
	}
	return strings.Join(ph, ","), args
}
