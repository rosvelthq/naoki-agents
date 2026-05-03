package declared_requirements

import "naokiagents/service/core/application/interfaces"

// EnvRequirement is one runtime env declared by at least one repo's
// NAOKIFILE under WORKFLOWS.RUNTIME.ENVS. Default carries the raw
// declared value (which may contain `${VAR:-default}` interpolation
// syntax). DeclaredBy lists the repository ids that declare it, in
// stable lexicographic order.
type EnvRequirement struct {
	Name       string
	Default    string
	DeclaredBy []string
}

// SecretRequirement is one runtime secret reference declared by at
// least one repo's NAOKIFILE under WORKFLOWS.RUNTIME.SECRETS.
type SecretRequirement struct {
	Name       string
	Reference  string
	DeclaredBy []string
}

// Response is the aggregated declared-vs-configured view.
//
//   - Envs / Secrets are the de-duplicated set of declarations across
//     every linked repo's latest non-superseded virtual NAOKIFILE.
//   - ConfiguredEnvs / ConfiguredSecrets are the set of names already
//     stored on the project (cleartext envs and vault metadata names).
//   - MissingEnvs / MissingSecrets are the set difference: declared
//     names with no configured row. The UI uses these to drive the
//     "set up your runtime" prompt.
type Response struct {
	interfaces.UseCaseBaseResult
	Envs    []EnvRequirement
	Secrets []SecretRequirement

	ConfiguredEnvs    []string
	ConfiguredSecrets []string

	MissingEnvs    []string
	MissingSecrets []string
}
