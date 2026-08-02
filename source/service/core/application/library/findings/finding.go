// Package findings holds document diagnostics shared by NAOKIFILE and NSCRIPT
// lint use cases. Presentation maps Index back to a path or stdin label; core
// never sees host paths.
package findings

// Severity ranks a Finding. Error means the document is unusable; Warning means
// it is usable but suspect.
type Severity string

const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
)

// Finding is one diagnostic about one input document.
//
// Index is the position of the offending document in the command's input slice.
// Path is the location inside the document in domain terms (e.g.
// "IMAGE.BUILD[2].RUN"), and is empty when the finding is about the document as
// a whole (such as a parse failure).
type Finding struct {
	Index    int
	Path     string
	Message  string
	Severity Severity
}

// HasErrors reports whether any finding is fatal.
func HasErrors(list []Finding) bool {
	for _, f := range list {
		if f.Severity == SeverityError {
			return true
		}
	}
	return false
}
