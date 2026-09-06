package listdir

import (
	"naokiagents/service/core/application/library/tools/definition"
	"naokiagents/service/core/ports/output"
)

const Name = "list_dir"

const listDirCap = 1000

func (*Tool) Schema() output.ToolSchema {
	return definition.MustOutput(definition.ToolDefinition{
		Name: Name,
		Description: "Power directory listing (lean by default). Prefer find_files (glob) / grep (contents) to search. " +
			"Returns TOON: listed[{fields}], omitted[{omitted_fields}], chunk{…}, items_count. " +
			"items_count = visible immediate children of path (post-filter), independent of chunk size. " +
			"Default fields=path only. Opt-in listed: kind, child_count. Opt-in omitted: reason. " +
			"kinds filters file|dir (e.g. [\"dir\"] for a directory tree). pattern=regex before paging. " +
			"sort=name|mtime. limit/offset page only immediate children of path; child_limit caps nested expansion. " +
			"child_count is total visible children of a dir after kinds/pattern filters (even when nested rows are capped by child_limit). " +
			"Symlink directories are listed but not descended. " +
			"omitted lists immediate ignored/vcs entries at visited depths only (no descend into ignored parents).",
		Parameters: definition.ToolSchema{
			Type: definition.SchemaObject,
			Properties: map[string]*definition.ToolSchema{
				"workspace": definition.WorkspaceField,
				"path":      {Type: definition.SchemaString, Description: "Absolute or workspace-relative directory path."},
				"depth": {
					Type:        definition.SchemaInteger,
					Description: "Expand depth under each paged child. 1=base only (default). 2=one nested level.",
				},
				"limit": {
					Type:        definition.SchemaInteger,
					Description: "Chunk size for immediate children of path (default 25, max 1000).",
				},
				"offset": {
					Type:        definition.SchemaInteger,
					Description: "Skip this many immediate children of path.",
				},
				"child_limit": {
					Type:        definition.SchemaInteger,
					Description: "Max children listed per nested directory when depth>1 (default 5). Use child_count field to see totals.",
				},
				"pattern": {
					Type:        definition.SchemaString,
					Description: "Regex against path or basename (filters before chunking). Prefer find_files for glob search.",
				},
				"sort": {
					Type:        definition.SchemaString,
					Description: `Order: "name" (default) or "mtime" (newest first).`,
				},
				"kinds": {
					Type:        definition.SchemaArray,
					Description: `Filter entry kinds: "file" and/or "dir". Empty=both. ["dir"] = directory tree.`,
					Items:       &definition.ToolSchema{Type: definition.SchemaString},
				},
				"fields": {
					Type: definition.SchemaArray,
					Description: `listed columns. Default ["path"]. Add "kind", "child_count". "path" required if set. ` +
						`child_count respects kinds/pattern (e.g. kinds=["dir"] counts only subdirs).`,
					Items: &definition.ToolSchema{Type: definition.SchemaString},
				},
				"omitted_fields": {
					Type:        definition.SchemaArray,
					Description: `omitted columns. Default ["path"]. Add "reason" (gitignored|vcs|…). No child_count here.`,
					Items:       &definition.ToolSchema{Type: definition.SchemaString},
				},
				"recursive": {
					Type:        definition.SchemaBoolean,
					Description: "Legacy unlimited depth when depth omitted (still chunks base; still applies child_limit).",
				},
			},
			Required:             []string{"workspace", "path"},
			AdditionalProperties: definition.Ptr(false),
		},
	})
}
