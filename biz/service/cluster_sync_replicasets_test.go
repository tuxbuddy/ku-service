package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/tuxbuddy/kubuddy-service/pkg/authz"
	pkgcluster "github.com/tuxbuddy/kubuddy-service/pkg/cluster"
	"github.com/tuxbuddy/kubuddy-service/pkg/config"
	"github.com/tuxbuddy/kubuddy-service/pkg/db"
)

// 通过生产发现、分页、缓存和列表路径验证归属链，不预置同步任务或缓存记录。
func TestReplicaSetSync(t *testing.T) {
	var phase atomic.Int32
	const item = `{"metadata":{"name":"web-abc","namespace":"demo","uid":"rs-a","resourceVersion":"%d","annotations":{"deployment.kubernetes.io/revision":"4"},"ownerReferences":[{"apiVersion":"apps/v1","kind":"Deployment","uid":"deploy-a","name":"web","controller":true}]},"spec":{"replicas":%d}}`
	srv := newFakeAPIServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/apis":
			_, _ = fmt.Fprint(w, `{"groups":[{"name":"apps","preferredVersion":{"groupVersion":"apps/v1"}}]}`)
		case "/apis/apps/v1":
			_, _ = fmt.Fprint(w, `{"resources":[{"name":"deployments","kind":"Deployment"},{"name":"replicasets","kind":"ReplicaSet","namespaced":true},{"name":"replicasets/status","kind":"ReplicaSet"}]}`)
		case "/api/v1":
			_, _ = fmt.Fprint(w, `{"resources":[]}`)
		case "/apis/apps/v1/deployments":
			_, _ = fmt.Fprint(w, `{"metadata":{"resourceVersion":"10"},"items":[]}`)
		case "/apis/apps/v1/replicasets":
			switch phase.Load() {
			case 0:
				if r.URL.Query().Get("continue") == "next" {
					_, _ = fmt.Fprintf(w, `{"metadata":{"resourceVersion":"10"},"items":[%s]}`, fmt.Sprintf(item, 8, 1))
				} else {
					_, _ = fmt.Fprint(w, `{"metadata":{"resourceVersion":"10","continue":"next"},"items":[{"metadata":{"name":"web-abc","namespace":"elsewhere","uid":"rs-b","resourceVersion":"9"}}]}`)
				}
			case 1:
				http.Error(w, "forbidden", http.StatusForbidden)
			case 2:
				_, _ = fmt.Fprintf(w, `{"metadata":{"resourceVersion":"12"},"items":[%s]}`, fmt.Sprintf(item, 12, 0))
			}
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			http.NotFound(w, r)
		}
	})
	d := newFixTestDB(t)
	fixMigrate(t, d, &db.TableCluster{}, &db.TableClusterSyncTask{}, &db.TableClusterSyncData{})
	createArchiveTable(t, d)
	id := helmShortUID()
	fixInsertCluster(t, d, id, id, srv.URL)
	defer pkgcluster.Evict(id)
	s := &Services{DB: d, Cfg: &config.Config{}}
	defer func() { _ = s.StopWorkers(context.Background()) }()
	var row db.TableCluster
	if err := d.First(&row).Error; err != nil {
		t.Fatal(err)
	}
	if err := d.Model(&row).Update("cache_health_status", "ready").Error; err != nil {
		t.Fatal(err)
	}
	if err := s.fullSyncCluster(&row); err != nil {
		t.Fatal(err)
	}
	cr := cachedResourceByKey["apps/replicasets"]
	if cr == nil || cr.SyncType != "watch" || s.cachedResourceMap()["apps/replicasets"] != "watch" {
		t.Fatalf("expected incremental apps/replicasets sync, got %+v", cr)
	}
	check := func(count, cycles int64, rv, status string, replicas int) string {
		t.Helper()
		var tasks []db.TableClusterSyncTask
		if err := d.Where("cluster_id=? AND k8s_resource_name=?", id, "replicasets").Find(&tasks).Error; err != nil {
			t.Fatal(err)
		}
		if len(tasks) != 1 {
			t.Fatalf("expected one ReplicaSet task, got %d", len(tasks))
		}
		task := tasks[0]
		if task.K8sAPIGroup != "apps" || task.K8sAPIVersion != "apps/v1" || task.K8sKind != "ReplicaSet" ||
			task.FullSyncStatus != "success" || task.FullSyncEndTime == nil || task.ObjectCount != count ||
			task.IncrementalSyncCycleCount != cycles || task.K8sResourceVersion == nil || *task.K8sResourceVersion != rv ||
			status != "" && (task.IncrementalSyncStatus == nil || *task.IncrementalSyncStatus != status) ||
			cycles > 0 && task.IncrementalSyncEndTime == nil {
			t.Fatalf("phase %d task=%+v", phase.Load(), task)
		}
		q := K8sObjectQuery{ClusterID: id, ApiGroup: "apps", Resource: "replicasets", ClusterIDNamespaces: []string{id + "/demo"}, AliveType: "alive", PageSize: 1}
		res, err := s.ListK8sObjectsCore(q)
		if err != nil || res.Total != 1 || len(res.List) != 1 {
			t.Fatalf("namespace filter: %+v, err=%v", res, err)
		}
		body, err := json.Marshal(res.List[0].Payload.Data)
		if err != nil {
			t.Fatal(err)
		}
		var obj struct {
			APIVersion, Kind string
			Metadata         struct {
				UID, Namespace  string
				Annotations     map[string]string
				OwnerReferences []struct {
					UID, Kind  string
					Controller bool
				}
			}
			Spec struct{ Replicas *int }
		}
		if err := json.Unmarshal(body, &obj); err != nil {
			t.Fatal(err)
		}
		refs := obj.Metadata.OwnerReferences
		if obj.APIVersion != "apps/v1" || obj.Kind != "ReplicaSet" || obj.Metadata.UID != "rs-a" || obj.Metadata.Namespace != "demo" ||
			obj.Metadata.Annotations["deployment.kubernetes.io/revision"] != "4" || len(refs) != 1 || refs[0].UID != "deploy-a" ||
			refs[0].Kind != "Deployment" || !refs[0].Controller || obj.Spec.Replicas == nil || *obj.Spec.Replicas != replicas {
			t.Fatalf("phase %d unexpected cached object: %s", phase.Load(), body)
		}
		return task.ID
	}
	taskID := check(2, 0, "10", "", 1)

	// 集群同步成功不授予用户列表权限，Deployment 或跨命名空间权限也不能替代。
	q := K8sObjectQuery{ClusterID: id, ApiGroup: "apps", Resource: "replicasets", PageSize: 1, ClusterIDNamespaces: []string{id + "/*"}}
	for _, tc := range []struct {
		resource, verb string
		want           int64
	}{
		{"deployments", "list", 0}, {"replicasets", "get", 0}, {"replicasets", "list", 1},
	} {
		a := &authz.Authority{Namespace: map[string]map[string]map[string]bool{
			"apps->" + tc.resource: {id + "->demo": {tc.verb: true}},
		}}
		grant := listAccessFor(a, "apps", "replicasets")
		got, err := s.listK8sObjects(q, &grant)
		if err != nil || got.Total != tc.want || int64(len(got.List)) != tc.want {
			t.Fatalf("grant %+v: result=%+v err=%v", tc, got, err)
		}
	}
	phase.Store(1)
	s.incrementalSyncOnce(id, taskID, cr)
	check(2, 0, "10", "failed", 1)
	phase.Store(2)
	s.incrementalSyncOnce(id, taskID, cr)
	check(1, 1, "12", "processing", 0)
}
