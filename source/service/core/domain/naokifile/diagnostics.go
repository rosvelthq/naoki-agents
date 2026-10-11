package naokifile

// DiagnosticSeverity classifies a Lab diagnostic.
type DiagnosticSeverity string

const (
	DiagnosticError   DiagnosticSeverity = "ERROR"
	DiagnosticWarning DiagnosticSeverity = "WARNING"
	DiagnosticInfo    DiagnosticSeverity = "INFO"
)

// Diagnostic is a sanitized, UI-safe validation or evaluation message.
// Never includes secrets or full YAML dumps.
type Diagnostic struct {
	Code     string
	Severity DiagnosticSeverity
	Message  string
	Path     string // optional YAML path, e.g. IMAGE.PORTS
	Line     int    // 1-based; 0 when unknown
	Column   int    // 1-based; 0 when unknown
}
