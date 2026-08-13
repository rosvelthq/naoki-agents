package integrationrefs

import (
	"sort"

	"naokiagents/service/core/domain/integration"
)

var supabaseOutputs = map[string]integration.OutputDescriptor{
	"url":             {Key: "url", Label: "URL", RequiresTicket: true},
	"publishable-key": {Key: "publishable-key", Label: "Publishable key", RequiresTicket: true},
	"secret-key":      {Key: "secret-key", Label: "Secret key", Sensitive: true, RequiresTicket: true},
	"jwks-url":        {Key: "jwks-url", Label: "JWKS URL", RequiresTicket: true},
	"database-url":    {Key: "database-url", Label: "Database URL", Sensitive: true, RequiresTicket: true},
}

func Descriptor(provider integration.Provider, output string) (integration.OutputDescriptor, bool) {
	if provider != integration.ProviderSupabase {
		return integration.OutputDescriptor{}, false
	}
	descriptor, ok := supabaseOutputs[output]
	return descriptor, ok
}

func Descriptors(provider integration.Provider) []integration.OutputDescriptor {
	if provider != integration.ProviderSupabase {
		return nil
	}
	out := make([]integration.OutputDescriptor, 0, len(supabaseOutputs))
	for _, descriptor := range supabaseOutputs {
		out = append(out, descriptor)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}
