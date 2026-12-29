package service

import (
	"strings"
	"testing"
	"time"

	"github.com/tuxbuddy/kubuddy-service/pkg/authz"
	"github.com/tuxbuddy/kubuddy-service/pkg/db"
)

// Exercise the real WHERE, COUNT and pagination code with two clusters,
// including an intentionally mixed cluster/namespace fixture.
func TestCacheListAccess(t *testing.T) {
	s := newListPerfServices(t)
	d := s.DB
	ready := "ready"
	if err := d.Create(&db.TableCluster{ID: "c2", Name: "c2", CacheHealthStatus: &ready, CreateTime: time.Now()}).Error; err != nil {
		t.Fatal(err)
	}
	if err := d.Model(&db.TableClusterSyncData{}).Where("cluster_id = ?", "c1").Update("cluster_id_and_k8s_namespace", "c1/default").Error; err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct{ cluster, ns, name string }{{"c1", "private", "other"}, {"c2", "default", "second"}, {"c1", "", "root"}} {
		row := &db.TableClusterSyncData{ID: item.cluster + "/" + item.name, ClusterID: item.cluster, ClusterSyncTaskID: "t", K8sUID: item.name, K8sAPIVersion: "v1", K8sKind: "Pod", K8sResourceName: "pods", K8sName: item.name, ClusterIDAndK8sNamespace: mcpScopeColumn(item.cluster, item.ns)}
		if item.ns != "" {
			row.K8sNamespace = &item.ns
		}
		if err := d.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	// SQLite CREATE TABLE AS SELECT loses the datetime declarations needed by the driver.
	var schema string
	if err := d.Raw("SELECT sql FROM sqlite_master WHERE type = 'table' AND name = 'kb_cluster_sync_data'").Scan(&schema).Error; err != nil {
		t.Fatal(err)
	}
	if err := d.Exec(strings.Replace(schema, "kb_cluster_sync_data", "kb_cluster_sync_data_deleted", 1)).Error; err != nil {
		t.Fatal(err)
	}
	if err := d.Exec("INSERT INTO kb_cluster_sync_data_deleted SELECT * FROM kb_cluster_sync_data").Error; err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name      string
		grants    cacheListAccess
		requested []string
		total     int64
	}{
		{"no roles", cacheListAccess{}, nil, 0},
		{"exact namespace", cacheListAccess{namespaces: []string{"c1/default"}}, nil, 3},
		{"requested wildcard cannot expand", cacheListAccess{namespaces: []string{"c1/default"}}, []string{"c1/*"}, 3},
		{"different cluster", cacheListAccess{namespaces: []string{"c1/default"}}, []string{"c2/default"}, 0},
		{"different namespace", cacheListAccess{namespaces: []string{"c1/default"}}, []string{"c1/private"}, 0},
		{"cluster only", cacheListAccess{clusters: []string{"c1"}}, nil, 1},
		{"all cluster-scoped objects", cacheListAccess{clusters: []string{"*"}}, nil, 1},
		{"all namespaces of one cluster", cacheListAccess{namespaces: []string{"c1/*"}}, nil, 4},
		{"two namespace grants", cacheListAccess{namespaces: []string{"c1/*", "c2/default"}}, nil, 5},
		{"all namespaced objects", cacheListAccess{namespaces: []string{"*/*"}}, nil, 5},
		{"unbound named namespace", cacheListAccess{namespaces: []string{"*/default"}}, nil, 0},
		{"combined", cacheListAccess{clusters: []string{"c1"}, namespaces: []string{"c2/default"}}, nil, 2},
		{"administrator", cacheListAccess{clusters: []string{"*"}, namespaces: []string{"*/*"}}, nil, 6},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, state := range []string{"alive", "dead"} {
				for _, page := range []int64{1, 2} {
					q := K8sObjectQuery{Resource: "pods", PageSize: 2, PageNum: page, OrderBy: "name", AliveType: state, ClusterIDNamespaces: tc.requested}
					res, err := s.listK8sObjects(q, &tc.grants)
					if err != nil {
						t.Fatal(err)
					}
					want := max(int64(0), min(int64(2), tc.total-2*(page-1)))
					if res.Total != tc.total || int64(len(res.List)) != want {
						t.Fatalf("%s page %d: total=%d rows=%d; want %d and %d", state, page, res.Total, len(res.List), tc.total, want)
					}
					if tc.total == 3 {
						for _, item := range res.List {
							if item.ClusterID != "c1" || item.ID == "c1/other" || item.ID == "c1/root" {
								t.Fatalf("unexpected row %s", item.ID)
							}
						}
					}
				}
			}
		})
	}
}

func TestCacheListAuthority(t *testing.T) {
	if grant := listAccessFor(nil, "", "pods"); len(grant.namespaces) != 0 || len(grant.clusters) != 0 {
		t.Fatal("missing authority granted access")
	}
	a := &authz.Authority{Namespace: map[string]map[string]map[string]bool{"api->pods": {
		"c1->default": {string(authz.VerbList): true},
		"c2->default": {string(authz.VerbGet): true},
	}}}
	grant := listAccessFor(a, "", "pods")
	if len(grant.clusters) != 0 || len(grant.namespaces) != 1 || grant.namespaces[0] != "c1/default" {
		t.Fatalf("wrong scope %#v", grant)
	}
	if len(listAccessFor(a, "apps", "deployments").namespaces) != 0 {
		t.Fatal("unrelated resource inherited a grant")
	}
	delete(a.Namespace, "api->pods")
	if len(listAccessFor(a, "", "pods").namespaces) != 0 {
		t.Fatal("revoked permission was retained")
	}
}
