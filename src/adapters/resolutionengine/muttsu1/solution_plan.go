package muttsu1

type SolutionPlan struct {
	Steps         []PlanStep `json:"steps"`
	FilesToModify []string   `json:"files_to_modify"`
	FilesToCreate []string   `json:"files_to_create"`
	TestStrategy  string     `json:"test_strategy"`
}

type PlanStep struct {
	Order       int    `json:"order"`
	Description string `json:"description"`
	File        string `json:"file"`
	Action      string `json:"action"` // "modify", "create", "delete", "run"
}
