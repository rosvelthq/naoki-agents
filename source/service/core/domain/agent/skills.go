package agent

// Skill is a named capability advertised by a built-in agent.
type Skill string

const (
	SkillReact       Skill = "react"
	SkillTailwind    Skill = "tailwind"
	SkillShadcn      Skill = "shadcn"
	SkillTypeScript  Skill = "typescript"
	SkillVite        Skill = "vite"
	SkillGoHexagonal Skill = "go-hexagonal"
	SkillGoDomain    Skill = "go-domain"
	SkillGoUsecases  Skill = "go-usecases"
	SkillGoTesting   Skill = "go-testing"
	SkillDesignSys   Skill = "design-systems"
	SkillFigmaCode   Skill = "figma-to-code"
	SkillReactNative Skill = "react-native"
	SkillExpo        Skill = "expo"
	SkillSwiftUI     Skill = "swiftui"
	SkillUIKit       Skill = "uikit"
	SkillSQLMig      Skill = "sql-migrations"
	SkillRLS         Skill = "rls-policies"
	SkillRealtime    Skill = "realtime"
	SkillDebugging   Skill = "debugging"
	SkillLogTrace    Skill = "log-tracing"
	SkillNPM         Skill = "npm"
	SkillViteDebug   Skill = "vite-debug"
)

// AgentSkills maps each built-in agent ID to the skills it advertises.
// Used by the orchestrator classifier to match ticket intent to an agent.
var AgentSkills = map[string][]Skill{
	FullstackAgentID: {
		SkillReact, SkillTailwind, SkillTypeScript,
		SkillGoHexagonal, SkillGoDomain, SkillGoUsecases,
		SkillSQLMig, SkillRLS,
	},
	FrontendAgentID: {
		SkillReact, SkillTailwind, SkillShadcn, SkillTypeScript, SkillVite,
	},
	BackendAgentID: {
		SkillGoHexagonal, SkillGoDomain, SkillGoUsecases, SkillGoTesting,
	},
	DesignerAgentID: {
		SkillDesignSys, SkillFigmaCode, SkillTailwind,
	},
	ReactNativeAgentID: {
		SkillReactNative, SkillExpo, SkillTypeScript,
	},
	SwiftAgentID: {
		SkillSwiftUI, SkillUIKit,
	},
	SupabaseAgentID: {
		SkillSQLMig, SkillRLS, SkillRealtime,
	},
	BugSolverAgentID: {
		SkillDebugging, SkillLogTrace,
		SkillGoHexagonal, SkillReact, SkillSQLMig,
	},
	NPMSolverAgentID: {
		SkillNPM, SkillViteDebug, SkillTypeScript,
	},
}
