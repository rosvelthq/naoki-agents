package dto

type SolutionPlan struct {
	Steps         []PlanStep
	FilesToModify []string
	FilesToCreate []string
	TestStrategy  string
}

type PlanStep struct {
	Order       int
	Description string
	File        string
	Action      string // "modify", "create", "delete", "run"
}
