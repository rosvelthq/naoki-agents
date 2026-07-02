package projects

// EnvRequirement is one runtime env declared by at least one repo's
// NAOKIFILE under WORKFLOWS.ENVIRONMENT.VARIABLES. Default carries the raw
// declared value (which may contain `${VAR:-default}` interpolation
// syntax). DeclaredBy lists the repository ids that declare it, in
// stable lexicographic order.
type EnvRequirement struct {
	Name       string
	Default    string
	DeclaredBy []string
}

// SecretRequirement is retained for API shape compatibility. v2 NAOKIFILE
// no longer declares secrets inline — operators configure them in the
// project vault; [DeclaredView.ConfiguredSecrets] lists stored names.
type SecretRequirement struct {
	Name       string
	Reference  string
	DeclaredBy []string
}

// DeclaredView is the aggregated declared-vs-configured view.
//
//   - Envs lists VARIABLES declared across linked repos' NAOKIFILEs.
//   - Secrets is always empty in v2 (secrets are vault-only).
//   - ConfiguredEnvs / ConfiguredSecrets are names stored on the project.
//   - MissingEnvs are declared variable names with no project_env row.
//   - MissingSecrets is always empty in v2.
type DeclaredView struct {
	Envs    []EnvRequirement
	Secrets []SecretRequirement

	ConfiguredEnvs    []string
	ConfiguredSecrets []string

	MissingEnvs    []string
	MissingSecrets []string
}
