// Package tools provides agent-loop tools and workspace routing.
//
// Tool implementations live under [namespaces], one package per tool
// (e.g. fs/readfile, git/gitcommit, web/websearch, virtual/done).
// [workspaces] binds short workspace names to environments.
// [definition] holds provider-agnostic JSON schemas.
package tools
