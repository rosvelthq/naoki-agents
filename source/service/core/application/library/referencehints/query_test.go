package referencehints

import (
	"strings"
	"testing"
)

func TestQueriesNormalizesAndOrdersValues(t *testing.T) {
	queries := Queries(Ref{
		Content:   "  Personas\n\tque   viven  ",
		Component: "HeroCard",
		Label:     "Heading",
	})
	want := []Query{
		{Kind: QueryText, Value: "Personas que viven"},
		{Kind: QueryComponent, Value: "function HeroCard"},
		{Kind: QueryComponent, Value: "const HeroCard"},
		{Kind: QueryComponent, Value: "class HeroCard"},
		{Kind: QueryComponent, Value: "HeroCard ="},
		{Kind: QueryLabel, Value: "Heading"},
	}
	if len(queries) != len(want) {
		t.Fatalf("Queries() = %#v", queries)
	}
	for i := range want {
		if queries[i] != want[i] {
			t.Fatalf("Queries()[%d] = %#v, want %#v", i, queries[i], want[i])
		}
	}
}

func TestQueriesUsesBoundedSegmentsForLongText(t *testing.T) {
	content := "Start with ordinary words then hyperpersonalization observability orchestration identifiers and finish with another unmistakable phrase for visitors"
	queries := Queries(Ref{Content: content})
	if len(queries) < 1 || len(queries) > 2 {
		t.Fatalf("Queries() returned %d segments", len(queries))
	}
	for _, query := range queries {
		length := len([]rune(query.Value))
		if query.Kind != QueryText || length < segmentMin || length > segmentMax {
			t.Fatalf("segment = %#v, length %d", query, length)
		}
		if strings.Contains(query.Value, "  ") {
			t.Fatalf("segment was not normalized: %q", query.Value)
		}
	}
}

func TestQueriesOmitsEquivalentLabel(t *testing.T) {
	queries := Queries(Ref{Content: "PERSONAS QUE VIVEN", Label: "personas que viven"})
	if len(queries) != 1 || queries[0].Kind != QueryText {
		t.Fatalf("Queries() = %#v", queries)
	}
}
