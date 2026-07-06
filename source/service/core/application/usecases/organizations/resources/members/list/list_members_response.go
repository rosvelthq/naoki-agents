package list

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/organization"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	Members []organization.Member
	// AvatarSignedURLs holds a short-lived signed URL per member avatar, keyed by
	// member ID (D-27). Members without an avatar (or when storage is disabled)
	// are absent from the map.
	AvatarSignedURLs map[string]string
}
