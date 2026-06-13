package library

import decomplib "naokiagents/service/core/application/usecases/tickets/capabilities/decomposition/library"

type ChildTicket = decomplib.ChildTicket

type Parsed = decomplib.Parsed

const (
	MinChildren       = decomplib.MinChildren
	MaxChildren       = decomplib.MaxChildren
	MaxTitleLength    = decomplib.MaxTitleLength
	MaxLabelsPerChild = decomplib.MaxLabelsPerChild
)
