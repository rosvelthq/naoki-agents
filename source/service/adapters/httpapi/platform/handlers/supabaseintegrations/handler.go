package supabaseintegrations

import (
	"net/http"

	complete "naokiagents/service/core/application/usecases/organizations/capabilities/supabaseconnections/complete"
	start "naokiagents/service/core/application/usecases/organizations/capabilities/supabaseconnections/start"
	disconnect "naokiagents/service/core/application/usecases/organizations/resources/supabaseconnections/disconnect"
	listconnections "naokiagents/service/core/application/usecases/organizations/resources/supabaseconnections/list"
	discover "naokiagents/service/core/application/usecases/projects/capabilities/supabaseprojects/discover"
	link "naokiagents/service/core/application/usecases/projects/resources/integrationresources/link"
	listlinks "naokiagents/service/core/application/usecases/projects/resources/integrationresources/list"
	references "naokiagents/service/core/application/usecases/projects/resources/integrationresources/listreferences"
	rename "naokiagents/service/core/application/usecases/projects/resources/integrationresources/rename"
	unlink "naokiagents/service/core/application/usecases/projects/resources/integrationresources/unlink"
)

type Handler struct {
	start               *start.UseCase
	complete            *complete.UseCase
	listConnections     *listconnections.UseCase
	disconnect          *disconnect.UseCase
	discover            *discover.UseCase
	link                *link.UseCase
	listLinks           *listlinks.UseCase
	references          *references.UseCase
	rename              *rename.UseCase
	unlink              *unlink.UseCase
	callbackRedirectURL string
}

type Dependencies struct {
	Start               *start.UseCase
	Complete            *complete.UseCase
	ListConnections     *listconnections.UseCase
	Disconnect          *disconnect.UseCase
	Discover            *discover.UseCase
	Link                *link.UseCase
	ListLinks           *listlinks.UseCase
	References          *references.UseCase
	Rename              *rename.UseCase
	Unlink              *unlink.UseCase
	CallbackRedirectURL string
}

func NewHandler(deps Dependencies) *Handler {
	return &Handler{start: deps.Start, complete: deps.Complete, listConnections: deps.ListConnections,
		disconnect: deps.Disconnect, discover: deps.Discover, link: deps.Link, listLinks: deps.ListLinks,
		references: deps.References, rename: deps.Rename, unlink: deps.Unlink, callbackRedirectURL: deps.CallbackRedirectURL}
}

func (h *Handler) Enabled() bool                                      { return h != nil && h.start != nil && h.complete != nil }
func (h *Handler) CallbackEnabled() bool                              { return h.Enabled() && h.callbackRedirectURL != "" }
func (h *Handler) Recovery(handler http.HandlerFunc) http.HandlerFunc { return handler }
