package mcp

import mcpTools "codara/adapters/mcp/tools"

type toolsClient struct {
	client *Client
	config *Config // optional: used for lazy connect when a server is used but not yet connected (e.g. auth on first use)
}

func newToolsClient(client *Client, config *Config) mcpTools.Client {
	return &toolsClient{client: client, config: config}
}

func (c *toolsClient) Connect(name, command string, args []string, env []string) (mcpTools.Server, error) {
	s, err := c.client.Connect(name, command, args, env)
	if err != nil {
		return nil, err
	}
	return &toolsServer{server: s}, nil
}

func (c *toolsClient) ListTools(serverName string) ([]mcpTools.ToolDef, error) {
	if serverName != "" && c.client.Server(serverName) == nil && c.config != nil {
		_ = c.config.ConnectOne(c.client, serverName)
	}
	defs, err := c.client.ListTools(serverName)
	if err != nil {
		return nil, err
	}
	return mapToolDefs(defs), nil
}

func (c *toolsClient) ListAllTools() (map[string][]mcpTools.ToolDef, error) {
	all, err := c.client.ListAllTools()
	if err != nil {
		return nil, err
	}
	out := make(map[string][]mcpTools.ToolDef, len(all))
	for serverName, defs := range all {
		out[serverName] = mapToolDefs(defs)
	}
	return out, nil
}

func (c *toolsClient) ServerNames() []string {
	return c.client.ServerNames()
}

func (c *toolsClient) CallTool(serverName, toolName string, arguments map[string]any) (*mcpTools.ToolCallResponse, error) {
	if c.client.Server(serverName) == nil && c.config != nil {
		_ = c.config.ConnectOne(c.client, serverName)
	}
	resp, err := c.client.CallTool(serverName, toolName, arguments)
	if err != nil {
		return nil, err
	}
	if resp == nil {
		return nil, nil
	}
	return mapCallResponse(resp), nil
}

type toolsServer struct {
	server *Server
}

func (s *toolsServer) Info() mcpTools.ServerInfo {
	info := s.server.Info()
	return mcpTools.ServerInfo{Name: info.Name, Version: info.Version}
}

func (s *toolsServer) Capabilities() mcpTools.ServerCaps {
	caps := s.server.Capabilities()
	return mcpTools.ServerCaps{
		HasTools:     caps.Tools != nil,
		HasResources: caps.Resources != nil,
		HasPrompts:   caps.Prompts != nil,
	}
}

func mapToolDefs(in []ToolDef) []mcpTools.ToolDef {
	out := make([]mcpTools.ToolDef, 0, len(in))
	for _, d := range in {
		out = append(out, mcpTools.ToolDef{
			Name:        d.Name,
			Description: d.Description,
			InputSchema: []byte(d.InputSchema),
		})
	}
	return out
}

func mapCallResponse(in *ToolCallResponse) *mcpTools.ToolCallResponse {
	if in == nil {
		return nil
	}
	out := &mcpTools.ToolCallResponse{IsError: in.IsError}
	out.Content = make([]mcpTools.Content, 0, len(in.Content))
	for _, c := range in.Content {
		out.Content = append(out.Content, mcpTools.Content{
			Type:     c.Type,
			Text:     c.Text,
			MimeType: c.MimeType,
			Data:     c.Data,
			URI:      c.URI,
		})
	}
	return out
}
