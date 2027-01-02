package service

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/tuxbuddy/kubuddy-service/pkg/db"
)

func TestAgentWorkloadsUseEachObjectsNamespace(t *testing.T) {
	items := []any{
		map[string]any{"name": "api", "namespace": "qa", "kind": "Deployment", "resource": "deployments"},
		map[string]any{"name": "api", "namespace": "dev", "kind": "StatefulSet", "resource": "statefulsets"},
	}
	original := map[string]any{"items": items, "deployments": []any{items[0]}}
	args := map[string]any{"clusterId": "cluster", "namespace": "", "view": "table", "limit": 2}
	result := map[string]any{"data": original}
	meta := map[string]any{"continueToken": "2"}
	agentFormatList("list_workloads", args, result, meta)
	expected := []any{
		[]any{"Deployment", "qa", "api", nil, "/k8s/cluster/apps/v1/namespaces/qa/deployments/api"},
		[]any{"StatefulSet", "dev", "api", nil, "/k8s/cluster/apps/v1/namespaces/dev/statefulsets/api"},
	}
	if !reflect.DeepEqual(result["data"].(map[string]any)["rows"], expected) || meta["truncated"] != true || meta["returned"] != 2 {
		t.Fatalf("wrong namespaced table: %#v, %#v", result, meta)
	}
	full := map[string]any{"data": original}
	args["view"] = "full"
	agentFormatList("list_workloads", args, full, map[string]any{})
	if !reflect.DeepEqual(full["data"], original) || len(items[0].(map[string]any)) != 4 {
		t.Fatal("switching views lost the grouped workload data or mutated an item")
	}
}

func TestAgentCachedCustomResourceScopes(t *testing.T) {
	services := newTaskSummaryServices(t)
	if err := services.DB.AutoMigrate(&db.TableClusterSyncData{}); err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct{ cluster, namespace, name string }{
		{"other", "", "external"}, {"cluster", "zeta", "z"}, {"cluster", "qa", "b"}, {"cluster", "qa", "a"},
		{"cluster", "", "cluster-wide"}, {"cluster", "null", "unscoped"},
	} {
		ns := item.namespace
		row := db.TableClusterSyncData{
			ID: item.name, ClusterID: item.cluster, K8sUID: item.name, ClusterSyncTaskID: "widgets",
			K8sAPIGroup: "example.org", K8sAPIVersion: "example.org/v2", K8sKind: "Widget",
			K8sName: item.name, K8sResourceName: "widgets", ClusterIDAndK8sNamespace: item.cluster + "/" + ns,
		}
		if ns != "null" {
			row.K8sNamespace = &ns
		}
		if err := services.DB.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		ns            string
		namespaced    bool
		offset, limit int
		names         []string
	}{
		{"", true, 0, 4, []string{"a", "b", "z"}},
		{"", true, 1, 1, []string{"b"}},
		{"qa", true, 0, 4, []string{"a", "b"}},
		{"missing", true, 0, 4, []string{}},
		{"", false, 0, 4, []string{"unscoped", "cluster-wide"}},
	} {
		got, err := mcpCachedCustomResources("cluster", tc.ns, "example.org", "widgets", tc.namespaced, tc.offset, tc.limit)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		var data []any
		if err := json.Unmarshal(raw, &data); err != nil {
			t.Fatal(err)
		}
		names := make([]string, 0, len(data))
		for _, item := range data {
			names = append(names, item.(map[string]any)["name"].(string))
		}
		if !reflect.DeepEqual(names, tc.names) {
			t.Fatalf("scope %v: got %v", tc, names)
		}
		if tc.ns == "qa" {
			result := map[string]any{"data": data}
			agentFormatList("list_custom_resources", map[string]any{"clusterId": "cluster", "resource": "widgets", "apiGroup": "example.org"}, result, map[string]any{})
			row := result["data"].([]any)[0].(map[string]any)
			if row["consolePath"] != "/k8s/cluster/example.org/v2/namespaces/qa/widgets/a" {
				t.Fatalf("unexpected resource link: %#v", row)
			}
		}
	}
}
