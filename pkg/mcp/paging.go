package mcp

import "encoding/json"

// IsPagedTool identifies the list handlers sharing the console paging contract.
// list_plan_events uses its own event cursor.
func IsPagedTool(name string) bool {
	switch name {
	case "list_clusters", "list_namespaces", "list_workloads", "list_k8s", "list_events", "list_custom_resources", "list_endpoints":
		return true
	}
	return false
}

// Extend the generated upstream schemas once, before the registry is read.
// The static manifest, tool explorer, and negotiated list all use these values.
func init() {
	for i := range Tools {
		t := &Tools[i]
		if !IsPagedTool(t.Name) {
			continue
		}
		var schema map[string]any
		if err := json.Unmarshal(t.InputSchema, &schema); err != nil {
			panic("Invalid built-in schema for " + t.Name)
		}
		props, _ := schema["properties"].(map[string]any)
		if props == nil {
			props = map[string]any{}
			schema["properties"] = props
		}
		props["view"] = map[string]any{"type": "string", "enum": []string{"summary", "table", "full"}, "default": "summary", "description": "Summary by default. Use table for columns and rows, full for original fields."}
		props["limit"] = map[string]any{"type": "integer", "minimum": 1, "maximum": 500, "default": 50}
		props["continueToken"] = map[string]any{"type": "string", "description": "Pass meta.continueToken from the previous page without modification."}
		raw, err := json.Marshal(schema)
		if err != nil {
			panic(err)
		}
		t.InputSchema = raw
	}
}
