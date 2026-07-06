package list

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/organization"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	Agents []organization.Agent
	// AvatarSignedURLs holds a short-lived signed URL per agent avatar, keyed by
	// agent ID (D-27). Agents without an avatar (or when storage is disabled) are
	// absent from the map.
	AvatarSignedURLs map[string]string
}
