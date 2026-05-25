package outbound

// Payload is generic render context for notifications. Key conventions depend on
// Scope.Kind (documented in .context/06-notifier-scope.md); domain does not validate keys.
type Payload map[string]string
