package sysconf

// AgentPolicy is opt-in. A missing policy retains manual approval and the
// original MCP wire format. Rules never replace the target cluster's RBAC.
type AgentPolicy struct {
	Mode              string      `json:"mode"`
	Allow             []AgentRule `json:"allow"`
	Deny              []AgentRule `json:"deny"`
	ToolLanguage      string      `json:"toolLanguage,omitempty"`
	Annotations       bool        `json:"annotations,omitempty"`
	StructuredContent bool        `json:"structuredContent,omitempty"`
	OutputSchema      bool        `json:"outputSchema,omitempty"`
}

// Dimensions are ANDed, alternatives in one dimension are ORed. IDs are the
// server's canonical IDs, not display names supplied by the MCP client.
type AgentRule struct {
	ID           string   `json:"id"`
	Description  string   `json:"description,omitempty"`
	Disabled     bool     `json:"disabled,omitempty"`
	Users        []string `json:"users,omitempty"`
	Groups       []string `json:"groups,omitempty"`
	Tools        []string `json:"tools,omitempty"`
	Clients      []string `json:"clients,omitempty"`
	Clusters     []string `json:"clusters,omitempty"`
	Namespaces   []string `json:"namespaces,omitempty"`
	APIGroups    []string `json:"apiGroups,omitempty"`
	Resources    []string `json:"resources,omitempty"`
	Names        []string `json:"names,omitempty"`
	DangerLevels []string `json:"dangerLevels,omitempty"`
	MinReplicas  *int     `json:"minReplicas,omitempty"`
	MaxReplicas  *int     `json:"maxReplicas,omitempty"`
}
