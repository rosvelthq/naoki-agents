package appvars

import (
	"testing"
	"time"
)

func TestActiveModels_DedupesAliasesAndSkipsRetired(t *testing.T) {
	past := time.Now().Add(-time.Hour)
	r := NewRegistry()
	err := r.Replace(SnapshotData{Models: []LLMModel{
		{ID: "m1", Provider: "gemini", Key: "3_6_FLASH", Model: "gemini-3.6-flash", Release: "3.6", MaxTokenCapacity: 1, SoftCapacityLimitPercentage: 90, PublishedAt: past},
		{ID: "m2", Provider: "openai", Key: "GPT_4O", Model: "gpt-4o", Release: "4o", MaxTokenCapacity: 1, SoftCapacityLimitPercentage: 90, PublishedAt: past, RetiredAt: &past},
	}})
	if err != nil {
		t.Fatal(err)
	}
	got := r.ActiveModels(time.Time{})
	if len(got) != 1 || got[0].ID != "m1" {
		t.Fatalf("ActiveModels = %+v", got)
	}
}
