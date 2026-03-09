package dto

type ExplorationNotes struct {
	RelevantFiles []string `json:"relevant_files"`
	Dependencies  []string `json:"dependencies"`
	AffectedParts []string `json:"affected_parts"`
	Observations  []string `json:"observations"`
}
