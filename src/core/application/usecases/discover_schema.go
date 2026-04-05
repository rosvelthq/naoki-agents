package usecases

import (
	"naokiagents/core/application/usecases/issues/discoverschema"
	"naokiagents/core/ports/output"
)

type DiscoverSchema = discoverschema.DiscoverSchema

func NewDiscoverSchema(tracker output.IssueTracker, schemaStore output.SchemaStore, llm output.LLMClient, logger output.Logger) *DiscoverSchema {
	return discoverschema.NewDiscoverSchema(tracker, schemaStore, llm, logger)
}
