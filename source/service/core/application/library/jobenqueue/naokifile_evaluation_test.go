package jobenqueue_test

import (
	"encoding/json"
	"testing"

	"naokiagents/service/core/application/library/jobenqueue"
)

func TestNaokifileEvaluation_PayloadBytes(t *testing.T) {
	raw, err := jobenqueue.NaokifileEvaluation{RepositoryID: "repo-1"}.PayloadBytes()
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["repository_id"] != "repo-1" {
		t.Fatalf("repository_id = %v", doc["repository_id"])
	}
}
