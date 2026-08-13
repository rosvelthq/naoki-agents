package supabaseintegrations

type startRequest struct{ DisplayName, ConnectionID, ReturnPath string }
type completeRequest struct {
	Code  string `json:"code"`
	State string `json:"state"`
}
type linkRequest struct {
	ConnectionID    string `json:"connection_id"`
	Slug            string `json:"slug"`
	RemoteProjectID string `json:"remote_project_id"`
}

type renameRequest struct {
	Slug string `json:"slug"`
}
