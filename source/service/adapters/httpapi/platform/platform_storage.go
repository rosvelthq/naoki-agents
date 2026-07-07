package platform

import (
	avatarspkg "naokiagents/service/adapters/httpapi/platform/handlers/avatars"
	orgstoragepkg "naokiagents/service/adapters/httpapi/platform/handlers/orgstorage"
	getavatar "naokiagents/service/core/application/usecases/identity/resources/avatars/get"
	removeavatar "naokiagents/service/core/application/usecases/identity/resources/avatars/remove"
	setavatar "naokiagents/service/core/application/usecases/identity/resources/avatars/set"
)

// AvatarsHandler serves account avatar routes (/v1/me/avatar), auth tier.
type AvatarsHandler = avatarspkg.Handler

// OrgStorageHandler serves org-scoped image routes (logo, agent avatar).
type OrgStorageHandler = orgstoragepkg.Handler

func NewAvatarsHandler(set *setavatar.UseCase, get *getavatar.UseCase, remove *removeavatar.UseCase) *AvatarsHandler {
	return avatarspkg.NewHandler(set, get, remove)
}

func NewOrgStorageHandler() *OrgStorageHandler {
	return orgstoragepkg.NewHandler()
}
