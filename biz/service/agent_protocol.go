package service

import (
	"bytes"
	"encoding/json"
	"errors"
	"maps"
	"net/url"
	"strconv"
	"strings"

	"github.com/tuxbuddy/kubuddy-service/pkg/mcp"
	"github.com/tuxbuddy/kubuddy-service/pkg/orderedmap"
	"github.com/tuxbuddy/kubuddy-service/pkg/sysconf"
)

var agentEnglish = map[string]string{
	"append_step_to_plan":       "Preflight one change and add it to a draft plan.",
	"apply_plan":                "Execute approved steps with a single-use approval token.",
	"apply_plan_after_approval": "Wait for approval and apply authorized steps.",
	"await_plan_events":         "Wait for events after a cursor in your plan event stream.",
	"await_plan_result":         "Wait for an approval or execution result.",
	"await_plan_results":        "Wait for results of multiple plans.",
	"check_permission":          "Check whether the current user can perform a Kubernetes action.",
	"create_plan":               "Start a draft change plan. Keep its task ID for subsequent calls.",
	"diagnose_workload":         "Inspect workload health, pods and recent events.",
	"exec_pod":                  "Run a permitted read-only command in a pod container.",
	"finalize_plan":             "Submit a draft for policy evaluation and approval.",
	"get_k8s":                   "Read one Kubernetes resource by cluster, group, resource and name.",
	"get_node_metrics":          "Fetch CPU and memory measurements for a node.",
	"get_plan_approve_status":   "Check approval status, selected steps and execution eligibility.",
	"get_pod":                   "Inspect one pod and its container statuses.",
	"get_pod_logs":              "Read bounded pod container logs.",
	"get_pod_metrics":           "Read pod CPU and memory usage.",
	"get_workload":              "Inspect a Deployment, StatefulSet or DaemonSet.",
	"get_workload_history":      "Read workload revisions for comparison and rollback.",
	"list_clusters":             "List clusters visible to the current user.",
	"list_custom_resources":     "List cached instances of an authorized custom resource.",
	"list_endpoints":            "Inspect service endpoints.",
	"list_events":               "List Kubernetes events in the selected scope.",
	"list_k8s":                  "List Kubernetes objects. Use continueToken for subsequent pages.",
	"list_namespaces":           "List authorized namespaces in a cluster.",
	"list_plan_events":          "Read change-plan events beginning at the supplied cursor.",
	"list_workloads":            "List Deployments, StatefulSets and DaemonSets in a namespace.",
	"prometheus_buildinfo":      "Read the configured Prometheus server's build information.",
	"prometheus_label_values":   "List values for a Prometheus label.",
	"prometheus_query":          "Run an instant PromQL query.",
	"prometheus_query_range":    "Run a bounded PromQL range query.",
	"apply_k8s":                 "Create or replace a Kubernetes object from YAML. Supports dry run.",
	"patch_k8s":                 "Patch a single Kubernetes object.",
	"delete_k8s":                "Delete a named Kubernetes object.",
	"delete_k8s_collection":     "Delete objects matching a selector. Review the scope first.",
	"drain_node":                "Drain a cluster node by evicting eligible pods.",
	"evict_pod":                 "Request eviction of a single pod.",
	"exec_pod_change":           "Run a mutating command in an approved pod container.",
	"scale_workload":            "Set a Deployment or StatefulSet replica count.",
	"rollback_workload":         "Roll back a Deployment to a prior revision.",
	"restart_workload":          "Trigger a rolling restart of a workload.",
}

func agentDescription(t *mcp.Tool, p *sysconf.AgentPolicy) string {
	en := agentEnglish[t.Name]
	if en == "" || p == nil {
		return t.Description
	}
	switch p.ToolLanguage {
	case "en":
		return en
	case "both":
		return t.Description + "\n" + en
	}
	return t.Description
}

func agentReadonly(t *mcp.Tool) bool {
	return !t.PlanOnly && !mcp.IsPlanTool(t.Name) && t.Name != "exec_pod"
}

func agentCatalog(visible []*mcp.Tool, p *sysconf.AgentPolicy, params map[string]any) (*orderedmap.Map, error) {
	start := 0
	if cursor := mcpArg(params, "cursor"); cursor != "" {
		offset, err := strconv.Atoi(cursor)
		if err != nil || offset < 0 || offset > len(visible) {
			return nil, errors.New("invalid cursor")
		}
		start = offset
	}
	end := min(start+min(max(1, mcpArgInt(params, "limit", 50)), 100), len(visible))
	tools := make([]any, 0, end-start)
	for _, t := range visible[start:end] {
		entry := orderedmap.New().Put("name", t.Name).Put("description", agentDescription(t, p)).Put("inputSchema", t.InputSchema)
		if p != nil && p.Annotations {
			entry.Put("annotations", map[string]any{"readOnlyHint": agentReadonly(t), "destructiveHint": t.PlanOnly || t.Name == "apply_plan" || t.Name == "apply_plan_after_approval", "openWorldHint": true})
		}
		if p != nil && p.OutputSchema && p.StructuredContent && agentReadonly(t) {
			entry.Put("outputSchema", map[string]any{"type": "object", "properties": map[string]any{"success": map[string]string{"type": "boolean"}, "summary": map[string]string{"type": "string"}}, "additionalProperties": true})
		}
		tools = append(tools, entry)
	}
	result := orderedmap.New().Put("tools", tools)
	if end < len(visible) {
		result.Put("nextCursor", strconv.Itoa(end))
	}
	return result, nil
}

func agentResult(name string, args map[string]any, content *orderedmap.Map, p *sysconf.AgentPolicy) *orderedmap.Map {
	t, ok := mcp.Find(name)
	if !ok || content == nil || !agentReadonly(&t) {
		return content
	}
	var result map[string]any
	decoder := json.NewDecoder(bytes.NewBufferString(mcpContentText(content)))
	decoder.UseNumber()
	if decoder.Decode(&result) != nil || result == nil {
		return content
	}
	if result["success"] == true {
		meta, _ := result["meta"].(map[string]any)
		if meta == nil {
			meta = map[string]any{}
			result["meta"] = meta
		}
		if mcp.IsPagedTool(name) {
			agentFormatList(name, args, result, meta)
		}
		if cluster := mcpArg(args, "clusterId"); cluster != "" {
			meta["consolePath"] = "/cluster/clusters/" + url.PathEscape(cluster)
			if name == "get_k8s" || name == "get_pod" || name == "get_workload" {
				obj, _ := result["data"].(map[string]any)
				if link := agentResourceLink(args, obj); link != "" {
					meta["consolePath"] = link
				}
			}
		}
		if data, err := json.Marshal(result); err == nil {
			content.Put("content", []any{orderedmap.New().Put("type", "text").Put("text", string(data))})
		}
	}
	if p != nil && p.StructuredContent {
		content.Put("structuredContent", result)
	}
	return content
}

func agentResourceLink(args, obj map[string]any) string {
	cluster, resource, ns, name := mcpArg(args, "clusterId"), mcpArg(args, "resource"), mcpArg(args, "namespace"), mcpArg(args, "name")
	metadata, _ := obj["metadata"].(map[string]any)
	if v := mcpArg(metadata, "name"); v != "" {
		name = v
	}
	if v := mcpArg(metadata, "namespace"); v != "" {
		ns = v
	}
	if resource == "" {
		resource = mcpKindResources[mcpArg(obj, "kind")]
	}
	if cluster == "" || resource == "" || name == "" {
		return ""
	}
	group, version := mcpArg(args, "apiGroup"), "v1"
	if gv := mcpArg(obj, "apiVersion"); gv != "" {
		if g, v, ok := strings.Cut(gv, "/"); ok {
			group, version = g, v
		} else {
			version = gv
		}
	}
	if group == "" {
		group = "api"
	}
	path := "/k8s/" + url.PathEscape(cluster) + "/" + url.PathEscape(group) + "/" + url.PathEscape(version)
	if ns != "" {
		path += "/namespaces/" + url.PathEscape(ns)
	}
	return path + "/" + url.PathEscape(resource) + "/" + url.PathEscape(name)
}

func agentPageSize(args map[string]any) int { return min(500, max(1, mcpArgInt(args, "limit", 50))) }
func agentPageOffset(args map[string]any) int {
	token := mcpArg(args, "continueToken")
	if token == "" {
		return 0
	}
	n, err := strconv.Atoi(token)
	if err != nil || n < 0 || n > 10000000 {
		return -1
	}
	return n
}

func agentFormatList(name string, args, result, meta map[string]any) {
	data, _ := result["data"].(map[string]any)
	items, _ := result["data"].([]any)
	key := "items"
	switch name {
	case "list_clusters":
		key = "clusters"
	case "list_namespaces":
		key = "namespaces"

	}
	if data != nil {
		items, _ = data[key].([]any)
	}
	if name == "list_clusters" || name == "list_namespaces" {
		offset := agentPageOffset(args)
		if offset < 0 || offset > len(items) {
			result["success"] = false
			result["summary"] = "Invalid or stale continueToken. Retry without it."
			result["data"] = nil
			return
		}
		end := min(offset+agentPageSize(args), len(items))
		meta["total"] = len(items)
		if end < len(items) {
			meta["continueToken"] = strconv.Itoa(end)
		}
		items = items[offset:end]
	}
	meta["returned"] = len(items)
	if token := mcpArg(meta, "continueToken"); token != "" {
		meta["truncated"] = true
		meta["nextArguments"] = map[string]any{"continueToken": token, "limit": agentPageSize(args)}
		meta["hint"] = "Repeat this tool with the same filters and the next continueToken."
	} else {
		meta["truncated"] = false
	}
	view := mcpArg(args, "view")
	if view == "" {
		view = "summary"
	}
	meta["view"] = view
	summary := make([]any, 0, len(items))
	fields := []string{"kind", "namespace", "name", "status", "consolePath"}
	for _, raw := range items {
		obj, _ := raw.(map[string]any)
		row := map[string]any{}
		if obj != nil {
			if md, ok := obj["metadata"].(map[string]any); ok {
				row["kind"] = obj["kind"]
				row["name"] = md["name"]
				row["namespace"] = md["namespace"]
				if state, ok := obj["status"].(map[string]any); ok {
					for _, k := range []string{"phase", "readyReplicas", "availableReplicas", "numberReady", "succeeded"} {
						if state[k] != nil {
							row["status"] = state[k]
							break
						}
					}
				}
				if link := agentResourceLink(args, obj); link != "" {
					row["consolePath"] = link
				}
			} else {
				maps.Copy(row, obj)
				if name == "list_clusters" {
					row["consolePath"] = "/cluster/clusters/" + url.PathEscape(mcpArg(obj, "id"))
					row["kind"] = "Cluster"
				}
				if name == "list_custom_resources" || name == "list_workloads" || name == "list_events" || name == "list_endpoints" {
					params := map[string]any{"clusterId": args["clusterId"], "apiGroup": args["apiGroup"], "resource": args["resource"]}
					switch name {
					case "list_workloads":
						params["apiGroup"], params["resource"] = "apps", obj["resource"]
					case "list_events":
						params["apiGroup"], params["resource"] = "api", "events"
					case "list_endpoints":
						if obj["kind"] == "EndpointSlice" {
							params["apiGroup"], params["resource"] = "discovery.k8s.io", "endpointslices"
						} else {
							params["apiGroup"], params["resource"] = "api", "endpoints"
						}
					}
					if link := agentResourceLink(params, map[string]any{"metadata": obj, "apiVersion": obj["apiVersion"]}); link != "" {
						row["consolePath"] = link
					}
				}
			}
		} else {
			row["name"] = raw
			if name == "list_namespaces" {
				row["kind"] = "Namespace"
				row["consolePath"] = agentResourceLink(map[string]any{"clusterId": args["clusterId"], "resource": "namespaces", "name": raw}, nil)
			}
		}
		switch view {
		case "table":
			cells := make([]any, len(fields))
			for i, k := range fields {
				cells[i] = row[k]
			}
			summary = append(summary, cells)
		case "full":
			summary = append(summary, raw)
		default:
			summary = append(summary, row)
		}
	}
	switch {
	case view == "table":
		result["data"] = map[string]any{"columns": fields, "rows": summary}
	case name == "list_workloads" && view == "full": // Preserve the grouped format.
	case name == "list_workloads":
		result["data"] = summary
	case data != nil:
		if name == "list_namespaces" {
			data[key] = items
		} else {
			data[key] = summary
		}
		if _, ok := data["count"]; ok {
			data["count"] = len(items)
		}
	default:
		result["data"] = summary
	}
}

func agentNativePage(r *mcpResult, body any) {
	if result, ok := body.(map[string]any); ok {
		if md, ok := result["metadata"].(map[string]any); ok {
			if cursor := mcpArg(md, "continue"); cursor != "" {
				r.meta.Put("continueToken", cursor)
				r.meta.Put("truncated", true)
			}
		}
	}
}
