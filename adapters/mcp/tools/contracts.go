package mcptools

type ServerInfo struct {
	Name    string
	Version string
}

type ServerCaps struct {
	HasTools     bool
	HasResources bool
	HasPrompts   bool
}

type ToolDef struct {
	Name        string
	Description string
	InputSchema []byte
}

type Content struct {
	Type     string
	Text     string
	MimeType string
	Data     string
	URI      string
}

type ToolCallResponse struct {
	Content []Content
	IsError bool
}

type Server interface {
	Info() ServerInfo
	Capabilities() ServerCaps
}

type Client interface {
	Connect(name, command string, args []string, env []string) (Server, error)
	ListTools(serverName string) ([]ToolDef, error)
	ListAllTools() (map[string][]ToolDef, error)
	ServerNames() []string
	CallTool(serverName, toolName string, arguments map[string]any) (*ToolCallResponse, error)
}
