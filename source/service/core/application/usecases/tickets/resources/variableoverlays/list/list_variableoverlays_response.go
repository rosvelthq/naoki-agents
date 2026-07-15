package list

import "naokiagents/service/core/application/interfaces"

type OverlayItem struct {
	RepositoryID string
	Name         string
	ValueTarget  string
	Value        string
	Sensitive    bool
	Reference    string
}

type Response struct {
	interfaces.UseCaseBaseResponse
	Overlays []OverlayItem
}
