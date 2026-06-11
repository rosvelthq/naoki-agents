package dependencyanalyzer_test

import (
	"context"
	"strings"
	"testing"

	"naokiagents/service/core/application/services/dependencyanalyzer"
)

func TestClassifyConfidence(t *testing.T) {
	tests := []struct {
		conf float64
		want dependencyanalyzer.ConfidenceAction
	}{
		{conf: 0.71, want: dependencyanalyzer.ActionAutoBlock},
		{conf: 0.7, want: dependencyanalyzer.ActionSuggest},
		{conf: 0.5, want: dependencyanalyzer.ActionSuggest},
		{conf: 0.3, want: dependencyanalyzer.ActionSuggest},
		{conf: 0.29, want: dependencyanalyzer.ActionLogOnly},
		{conf: 0, want: dependencyanalyzer.ActionLogOnly},
	}
	for _, tc := range tests {
		if got := dependencyanalyzer.ClassifyConfidence(tc.conf); got != tc.want {
			t.Fatalf("ClassifyConfidence(%v) = %v, want %v", tc.conf, got, tc.want)
		}
	}
}

func TestAnalyzeDependencies_ValidatesTicketID(t *testing.T) {
	svc := dependencyanalyzer.NewStub()
	_, err := svc.AnalyzeDependencies(context.Background(), "  ")
	if err == nil || !strings.Contains(err.Error(), "ticket id required") {
		t.Fatalf("err = %v", err)
	}
}

func TestAnalyzeDependencies_EmptyResult(t *testing.T) {
	svc := dependencyanalyzer.NewStub()
	res, err := svc.AnalyzeDependencies(context.Background(), "t-1")
	if err != nil {
		t.Fatal(err)
	}
	if res.TicketID != "t-1" || len(res.Blockers) != 0 {
		t.Fatalf("result = %+v", res)
	}
}
