package lint

import (
	"naokiagents/service/core/application/interfaces"
)

// Command lints a batch of standalone NSCRIPT documents supplied as text.
type Command struct {
	interfaces.UseCaseBaseCommand

	// Scripts are the raw document contents, in caller order.
	Scripts []string

	// Variables are the overlay values a later script run would resolve against
	// (--dotenv / --envvar). Placeholders that neither Variables nor an inline
	// SET nor a ${VAR:-default} can satisfy are reported as warnings — not
	// errors, because the missing value may legitimately arrive from the
	// environment at run time.
	Variables map[string]string
}
