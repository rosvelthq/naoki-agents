package issue

type ChangeRelevance string

const (
	RelevanceNone      ChangeRelevance = "none"
	RelevanceCosmetic  ChangeRelevance = "cosmetic"
	RelevanceSubstance ChangeRelevance = "substance"
)

func (r ChangeRelevance) RequiresReprocessing() bool {
	return r == RelevanceSubstance
}
