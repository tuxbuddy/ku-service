package service

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/tuxbuddy/kubuddy-service/pkg/db"
)

func TestAgentGroupEvidence(t *testing.T) {
	now := time.Now()
	rows := []planSummaryRow{}
	scope := []planConflictScopePlan{}
	seed := func(id, cluster, ns, group, resource, yaml string) {
		args, err := json.Marshal(map[string]string{"namespace": ns, "clusterId": cluster, "apiGroup": group, "resource": resource, "yaml": yaml})
		if err != nil {
			t.Fatal(err)
		}
		rows = append(rows, planSummaryRow{PlanID: id, CreatedAt: now, Description: "same description", ClientName: "same client"})
		scope = append(scope, planConflictScopePlan{planID: id, steps: []db.TableMCPChangePlanStep{{PlanID: id, ToolName: "apply_k8s", ArgsJSON: new(string(args))}}})
	}
	service := `metadata: {namespace: ns, name: web}`
	seed("s", "c", "ns", "", "services", service)
	seed("ing", "c", "ns", "networking.k8s.io", "ingresses", `metadata: {namespace: ns, name: site}
spec: {rules: [{http: {paths: [{backend: {service: {name: web}}}]}}]}`)
	seed("same", "c", "ns", "", "services", service)
	seed("other", "other", "ns", "", "services", service)
	seed("ns", "c", "other", "", "services", `metadata: {namespace: other, name: web}`)
	seed("manual", "c", "ns", "", "services", service)
	rows[5].ClientTaskID = "manual:split"
	seed("cm", "c", "ns", "", "configmaps", `metadata: {namespace: ns, name: config}`)
	seed("deploy", "c", "ns", "apps", "deployments", `metadata: {namespace: ns, name: api, labels: {app.kubernetes.io/instance: qa}}
spec: {template: {spec: {volumes: [{configMap: {name: config}}]}}}`)
	seed("pvc", "c", "ns", "", "persistentvolumeclaims", `metadata: {namespace: ns, name: volume, labels: {app.kubernetes.io/instance: qa}}`)
	seed("old", "c", "ns", "", "services", service)
	rows[9].CreatedAt = now.Add(-25 * time.Hour)
	seed("standalone", "c", "ns", "", "", "")
	groups := agentBuildGroups(rows, scope)
	if len(groups) != 7 {
		t.Fatalf("unexpected groups: %+v", groups)
	}
	for _, indexes := range [][]int{{0, 1, 2}, {6, 7, 8}} {
		group := groups[rows[indexes[0]].ClientTaskID]
		if len(group.Reasons) != 2 || len(group.Members) != 3 {
			t.Fatal(group)
		}
		for _, index := range indexes {
			if rows[index].ClientTaskID != rows[indexes[0]].ClientTaskID {
				t.Fatalf("missing member: %+v", rows[index])
			}
		}
	}
	if rows[5].ClientTaskID != "manual:split" || rows[10].ClientTaskID != "auto:standalone" {
		t.Fatal(rows)
	}
	for _, row := range rows {
		if row.DeclaredID != "" {
			t.Fatal("presentation changed original task")
		}
	}
}
func TestAgentRollbackVersion(t *testing.T) {
	before := []byte(`{"metadata":{"uid":"u","resourceVersion":"1"}}`)
	after := []byte(`{"metadata":{"uid":"u","resourceVersion":"2"},"data":{"k":"v"}}`)
	current := []byte(`{"metadata":{"uid":"u","resourceVersion":"3"},"data":{"k":"v"},"status":{"ok":true}}`)
	rv, err := agentRollbackVersion(before, after, current)
	if err != nil || rv != "3" {
		t.Fatal(rv, err)
	}
	for _, data := range [][]byte{nil, before, []byte(`{"metadata":{"uid":"other","resourceVersion":"4"},"data":{"k":"v"}}`)} {
		if _, err := agentRollbackVersion(before, after, data); err == nil {
			t.Fatal("unexpected rollback eligibility")
		}
	}
}
