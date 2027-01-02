package service

import (
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/tuxbuddy/kubuddy-service/pkg/db"
)

type agentGroupMember struct {
	ID            string `json:"id"`
	Status        string `json:"status"`
	Description   string `json:"description"`
	TaskID        string `json:"taskId,omitempty"`
	Client        string `json:"client,omitempty"`
	RollbackSteps int    `json:"rollbackSteps,omitempty"`
	AppliedAt     string `json:"appliedAt,omitempty"`
}

type agentGroupDetail struct {
	Reasons []string
	Members []agentGroupMember
}

type agentLinks struct {
	targets, refs, labels map[string]bool
}

// Only recognize typed references at Kubernetes-defined paths. Arbitrary
// strings, tool descriptions and client names are not grouping evidence.
func (links *agentLinks) addStep(step *db.TableMCPChangePlanStep) {
	var args map[string]any
	if json.Unmarshal([]byte(derefStr(step.ArgsJSON)), &args) != nil {
		return
	}
	t := agentTargetFromArgs(step.ToolName, args)
	if t.Name == "" || t.Cluster == "" || t.Resource == "" {
		return
	}
	links.targets[t.objectKey()] = true
	if step.ToolName != "apply_k8s" {
		return
	}
	obj, err := mcpParseYAMLObject(mcpArg(args, "yaml"))
	if err != nil {
		return
	}
	ref := func(resource, name string) {
		if name == "" || t.Namespace == "" {
			return
		}
		other := agentTarget{Cluster: t.Cluster, Namespace: t.Namespace, Resource: resource, Name: name}
		links.refs[other.objectKey()] = true
	}
	child := func(m map[string]any, key string) map[string]any { v, _ := m[key].(map[string]any); return v }
	list := func(m map[string]any, key string) []any { v, _ := m[key].([]any); return v }
	meta := child(obj, "metadata")
	for key, value := range map[string]string{
		"instance": mcpArg(child(meta, "labels"), "app.kubernetes.io/instance"),
		"release":  mcpArg(child(meta, "annotations"), "meta.helm.sh/release-name"),
	} {
		if value != "" && t.Namespace != "" {
			links.labels[strings.Join([]string{t.Cluster, t.Namespace, key, value}, "\x00")] = true
		}
	}
	spec := child(obj, "spec")
	switch t.APIGroup + "/" + t.Resource {
	case "networking.k8s.io/ingresses":
		backend := func(m map[string]any) { ref("services", mcpArg(child(m, "service"), "name")) }
		backend(child(spec, "defaultBackend"))
		for _, rule := range list(spec, "rules") {
			r, _ := rule.(map[string]any)
			for _, path := range list(child(r, "http"), "paths") {
				p, _ := path.(map[string]any)
				backend(child(p, "backend"))
			}
		}
		for _, item := range list(spec, "tls") {
			tls, _ := item.(map[string]any)
			ref("secrets", mcpArg(tls, "secretName"))
		}
		return
	case "apps/deployments", "apps/daemonsets", "apps/statefulsets", "apps/replicasets", "batch/jobs":
		if t.Resource == "statefulsets" {
			ref("services", mcpArg(spec, "serviceName"))
		}
		spec = child(child(spec, "template"), "spec")
	case "batch/cronjobs":
		job := child(child(spec, "jobTemplate"), "spec")
		spec = child(child(job, "template"), "spec")
	case "/pods":
	default:
		return
	}
	ref("serviceaccounts", mcpArg(spec, "serviceAccountName"))
	for _, item := range list(spec, "volumes") {
		vol, _ := item.(map[string]any)
		ref("configmaps", mcpArg(child(vol, "configMap"), "name"))
		ref("secrets", mcpArg(child(vol, "secret"), "secretName"))
		ref("persistentvolumeclaims", mcpArg(child(vol, "persistentVolumeClaim"), "claimName"))
	}
	for _, key := range []string{"containers", "initContainers"} {
		for _, entry := range list(spec, key) {
			container, _ := entry.(map[string]any)
			for _, source := range list(container, "envFrom") {
				value, _ := source.(map[string]any)
				ref("configmaps", mcpArg(child(value, "configMapRef"), "name"))
				ref("secrets", mcpArg(child(value, "secretRef"), "name"))
			}
			for _, variable := range list(container, "env") {
				e, _ := variable.(map[string]any)
				value := child(e, "valueFrom")
				ref("configmaps", mcpArg(child(value, "configMapKeyRef"), "name"))
				ref("secrets", mcpArg(child(value, "secretKeyRef"), "name"))
			}
		}
	}
}

// Build the console view using only the owner's already loaded plans. Task
// IDs used by approval tokens and the MCP API are never overwritten in storage.
// Unrelated runs of a recurring job do not form one permanent change set.
func agentBuildGroups(rows []planSummaryRow, scope []planConflictScopePlan) map[string]agentGroupDetail {
	steps := make(map[string][]db.TableMCPChangePlanStep, len(scope))
	for _, p := range scope {
		steps[p.planID] = p.steps
	}
	parents := make([]int, len(rows))
	find := func(i int) int {
		for parents[i] != i {
			i = parents[i]
		}
		return i
	}
	reasons := make([][]string, len(rows))
	unite := func(i, j int, reason string) {
		a, b := find(i), find(j)
		if a != b {
			parents[max(a, b)] = min(a, b)
		}
		if !slices.Contains(reasons[i], reason) {
			reasons[i] = append(reasons[i], reason)
		}
	}
	task, labels, objects := map[string]int{}, map[string]int{}, map[string]int{}
	refs := map[string][]int{}
	members := make([]agentGroupMember, len(rows))
	for i, row := range rows {
		parents[i] = i
		manual := strings.HasPrefix(row.ClientTaskID, "manual:")
		m := agentGroupMember{ID: row.PlanID, Description: row.Description, Client: row.ClientName, TaskID: row.DeclaredID, Status: row.Status}
		links := agentLinks{map[string]bool{}, map[string]bool{}, map[string]bool{}}
		var last time.Time
		for j := range steps[row.PlanID] {
			st := &steps[row.PlanID][j]
			if st.Status == "APPLIED" && st.ToolName == "apply_k8s" && derefStr(st.BeforeObjJSON) != "" && derefStr(st.AfterObjJSON) != "" && derefStr(st.Resource) != "secrets" && (row.Status == "APPLIED" || row.Status == "PARTIAL_APPLIED") {
				m.RollbackSteps++
				if st.AppliedAt != nil && st.AppliedAt.After(last) {
					last = *st.AppliedAt
				}
			}
			if !manual {
				links.addStep(st)
			}
		}
		if !last.IsZero() {
			m.AppliedAt = last.UTC().Format("2006-01-02T15:04:05.000000000Z")
		}
		members[i] = m
		if manual {
			continue
		}
		if row.DeclaredID != "" {
			if j, ok := task[row.DeclaredID]; ok {
				unite(i, j, "同一任务标识")
			} else {
				task[row.DeclaredID] = i
			}
		}
		// Rows are newest first. Always compare to the newest occurrence of
		// the evidence instead of chaining together days of deployment history.
		recent := func(j int) bool { return rows[j].CreatedAt.Sub(row.CreatedAt).Abs() <= 24*time.Hour }
		match := func(index map[string]int, key, reason string) {
			if j, ok := index[key]; ok && recent(j) {
				unite(i, j, reason)
			} else {
				index[key] = i
			}
		}
		if row.DeclaredID == "" && row.DeclaredTitle != "" {
			match(task, "title:"+row.DeclaredTitle, "同一任务标题")
		}
		for key := range links.labels {
			match(labels, key, "归属标签")
		}
		for key := range links.targets {
			match(objects, key, "同一对象")
			for _, j := range refs[key] {
				if j != i && recent(j) {
					unite(i, j, "对象引用")
				}
			}
		}
		for key := range links.refs {
			if j, ok := objects[key]; ok && j != i && recent(j) {
				unite(i, j, "对象引用")
			}
			refs[key] = append(refs[key], i)
		}
	}
	details := map[string]agentGroupDetail{}
	for i := range rows {
		anchor := rows[find(i)]
		id := anchor.ClientTaskID
		if id == "" {
			id = "auto:" + anchor.PlanID
		}
		rows[i].ClientTaskID = id
		d := details[id]
		d.Members = append(d.Members, members[i])
		for _, reason := range reasons[i] {
			if !slices.Contains(d.Reasons, reason) {
				d.Reasons = append(d.Reasons, reason)
			}
		}
		details[id] = d
	}
	for i := range rows {
		row := &rows[i]
		d := details[row.ClientTaskID]
		if strings.HasPrefix(row.ClientTaskID, "auto:") && row.TaskTitle == "" {
			row.TaskTitle = d.Members[0].Description
			if row.TaskTitle == "" {
				row.TaskTitle = "独立计划 · " + d.Members[0].ID
			}
		}
	}
	return details
}
