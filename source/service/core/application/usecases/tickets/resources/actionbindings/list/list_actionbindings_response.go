package list

import "naokiagents/service/core/application/interfaces"

type Item struct {
	ActionKind     string
	Title          string
	Description    string
	Trigger        string
	Enabled        bool
	DefaultEnabled bool
	Bound           bool // true when a row exists in nk_action_bindings
}

type Response struct {
	interfaces.UseCaseBaseResponse
	Items []Item
}
