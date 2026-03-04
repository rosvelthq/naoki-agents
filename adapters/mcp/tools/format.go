package mcptools

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

func formatToolDefs(serverName string, defs []ToolDef) string {
	if len(defs) == 0 {
		return fmt.Sprintf("[%s] No tools available.", serverName)
	}

	var b strings.Builder
	b.WriteString(fmt.Sprintf("[%s] %d tool(s):\n", serverName, len(defs)))
	for _, t := range defs {
		desc := t.Description
		if desc == "" {
			desc = "(no description)"
		}
		b.WriteString(fmt.Sprintf("  - %s: %s\n", t.Name, desc))
		writeSchemaLines(&b, t.InputSchema)
	}
	return b.String()
}

func writeSchemaLines(b *strings.Builder, raw []byte) {
	if len(raw) == 0 {
		return
	}
	var schema map[string]any
	if json.Unmarshal(raw, &schema) != nil {
		return
	}
	props, ok := schema["properties"].(map[string]any)
	if !ok || len(props) == 0 {
		return
	}
	required := toStringSet(schema["required"])

	names := make([]string, 0, len(props))
	for name := range props {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, pname := range names {
		pmap, _ := props[pname].(map[string]any)
		ptype, _ := pmap["type"].(string)
		pdesc, _ := pmap["description"].(string)
		req := ""
		if required[pname] {
			req = ", required"
		}
		b.WriteString(fmt.Sprintf("      %s (%s%s): %s\n", pname, ptype, req, pdesc))
	}
}

func formatCallResponse(resp *ToolCallResponse) string {
	if resp == nil || len(resp.Content) == 0 {
		return "(no output)"
	}
	var parts []string
	for _, c := range resp.Content {
		switch c.Type {
		case "text":
			parts = append(parts, c.Text)
		case "image":
			parts = append(parts, fmt.Sprintf("[image: %s, %d bytes]", c.MimeType, len(c.Data)))
		case "resource":
			parts = append(parts, fmt.Sprintf("[resource: %s]", c.URI))
		default:
			parts = append(parts, fmt.Sprintf("[%s content]", c.Type))
		}
	}
	return strings.Join(parts, "\n")
}

func toStringSet(v any) map[string]bool {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make(map[string]bool, len(arr))
	for _, item := range arr {
		if s, ok := item.(string); ok {
			out[s] = true
		}
	}
	return out
}
