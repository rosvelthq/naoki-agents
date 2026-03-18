package muttsu1

type ExplorationNotes struct {
	RelevantFiles FlexStrings `json:"relevant_files"`
	Dependencies  FlexStrings `json:"dependencies"`
	AffectedParts FlexStrings `json:"affected_parts"`
	Observations  FlexStrings `json:"observations"`
}
