package workeractivity

import "time"

// DefaultFlushInterval is how often batched worker job liveness is persisted.
const DefaultFlushInterval = 30 * time.Second
