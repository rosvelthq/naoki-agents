package organization

// Canonical names for legacy org directives seeded before the Go prompt cutover.
// promptresolver injects equivalent frames from code; rows with these names are skipped.
const (
	DefaultDirectiveNameEvalSystem               = "evaluation-system"
	DefaultDirectiveNameExecFrame                = "execution-system-frame"
	DefaultDirectiveNameExecImplementationCommit = "execution-implementation-commit"
	DefaultDirectiveNameExecInvestigation        = "execution-investigation"
)

// IsLegacySeededDirective reports whether name is a pre-cutover default seeded on org create.
func IsLegacySeededDirective(name string) bool {
	switch name {
	case DefaultDirectiveNameEvalSystem,
		DefaultDirectiveNameExecFrame,
		DefaultDirectiveNameExecImplementationCommit,
		DefaultDirectiveNameExecInvestigation:
		return true
	default:
		return false
	}
}
