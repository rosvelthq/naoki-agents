package projects

// EnvRequirement is one runtime env declared by at least one linked repo
// (NAOKIFILE WORKFLOWS.ENVIRONMENT.VARIABLES and/or dotenv-family contracts
// discovered anywhere under the linked repo tree).
// Default carries the raw declared value when known (interpolation syntax
// allowed); empty when the key came only from a dotenv contract. DeclaredBy
// lists the repository ids that declare it, in stable lexicographic order.
type EnvRequirement struct {
	Name       string
	Default    string
	DeclaredBy []string
}

// DeclaredView is the aggregated declared-vs-configured view.
//
//   - Envs lists keys declared across linked repos.
//   - ConfiguredEnvs are names from wsp_variables across linked repos.
//   - ConfiguredSecrets are the sensitive subset of configured names.
//   - MissingEnvs are declared names lacking a configured row in at least
//     one declaring repo.
type DeclaredView struct {
	Envs []EnvRequirement

	ConfiguredEnvs    []string
	ConfiguredSecrets []string

	MissingEnvs []string
}
