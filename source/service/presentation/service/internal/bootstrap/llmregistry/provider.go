package llmregistry

import "naokiagents/services/llm/router"

func CanonicalConnectionID(id string) string { return router.CanonicalConnectionID(id) }
func ProviderForModel(model string) string   { return router.ProviderForModel(model) }
func StrictProviderForModel(model string) (string, bool) {
	return router.StrictProviderForModel(model)
}
func RouteProviderForModel(model string) (string, error) { return router.RouteProviderForModel(model) }
func APIModelID(model string) string                     { return router.APIModelID(model) }
