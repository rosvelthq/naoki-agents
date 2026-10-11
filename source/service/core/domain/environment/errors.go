package environment

import "errors"

// ErrBootDisabled is the preview kill switch INTERNAL:ENVIRONMENT:BOOT_DISABLED.
var ErrBootDisabled = errors.New("preview environment boots are temporarily disabled")
