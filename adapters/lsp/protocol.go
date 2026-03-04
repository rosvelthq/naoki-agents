package lsp

// Minimal LSP protocol types for the methods we use.
// LSP uses 0-based line and character.

// InitializeParams for initialize request.
type InitializeParams struct {
	ProcessID int                 `json:"processId,omitempty"`
	RootURI   string              `json:"rootUri"`
	Capabilities map[string]any   `json:"capabilities"`
}

// InitializeResult from initialize response.
type InitializeResult struct {
	Capabilities ServerCapabilities `json:"capabilities"`
}

// ServerCapabilities subset we care about.
type ServerCapabilities struct {
	DefinitionProvider         bool `json:"definitionProvider,omitempty"`
	ReferencesProvider         bool `json:"referencesProvider,omitempty"`
	HoverProvider              bool `json:"hoverProvider,omitempty"`
	DiagnosticsProvider        any  `json:"diagnosticsProvider,omitempty"`
	RenameProvider             any  `json:"renameProvider,omitempty"`
}

// TextDocumentPositionParams for definition, references, hover.
type TextDocumentPositionParams struct {
	TextDocument TextDocumentIdentifier `json:"textDocument"`
	Position     Position               `json:"position"`
}

// TextDocumentIdentifier is { uri: string }.
type TextDocumentIdentifier struct {
	URI string `json:"uri"`
}

// Position is 0-based line and character.
type Position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

// Location is a file range.
type Location struct {
	URI   string `json:"uri"`
	Range Range  `json:"range"`
}

// Range is start and end position.
type Range struct {
	Start Position `json:"start"`
	End   Position `json:"end"`
}

// Hover result.
type Hover struct {
	Contents any `json:"contents"`
}

// Diagnostic from the server.
type Diagnostic struct {
	Range   Range  `json:"range"`
	Message string `json:"message"`
	Severity int   `json:"severity,omitempty"`
	Source  string `json:"source,omitempty"`
}

// DidOpenTextDocumentParams for textDocument/didOpen.
type DidOpenTextDocumentParams struct {
	TextDocument TextDocumentItem `json:"textDocument"`
}

// TextDocumentItem for didOpen.
type TextDocumentItem struct {
	URI        string `json:"uri"`
	LanguageID string `json:"languageId"`
	Version    int    `json:"version"`
	Text       string `json:"text"`
}

// RenameParams for textDocument/rename.
type RenameParams struct {
	TextDocument TextDocumentIdentifier `json:"textDocument"`
	Position     Position               `json:"position"`
	NewName      string                 `json:"newName"`
}

// WorkspaceEdit is the result of rename.
type WorkspaceEdit struct {
	Changes map[string][]TextEdit `json:"changes,omitempty"`
}

// TextEdit is a single edit.
type TextEdit struct {
	Range   Range  `json:"range"`
	NewText string `json:"newText"`
}
