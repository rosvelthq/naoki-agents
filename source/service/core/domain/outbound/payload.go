package outbound

// Payload is generic render context for notifications. Key conventions depend on
// Scope.Kind; domain does not validate keys.
type Payload map[string]string
