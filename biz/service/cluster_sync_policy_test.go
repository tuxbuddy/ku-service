package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/tuxbuddy/kubuddy-service/model/cluster"
	pkgcluster "github.com/tuxbuddy/kubuddy-service/pkg/cluster"
	"github.com/tuxbuddy/kubuddy-service/pkg/config"
	"github.com/tuxbuddy/kubuddy-service/pkg/db"
	"github.com/tuxbuddy/kubuddy-service/pkg/sysconf"
)

func TestClusterSyncScopeParse(t *testing.T) {
	for name, raw := range map[string]config.ClusterSyncScopes{
		"empty uid":           {"": {Live: true}},
		"untrimmed uid":       {" a": {Live: true}},
		"live with resources": {"a": {Live: true, Resources: []string{"core/pods"}}},
		"empty resources":     {"a": {}},
		"leading slash":       {"a": {Resources: []string{"/pods"}}},
		"duplicate resource":  {"a": {Resources: []string{"core/pods", "core/pods"}}},
		"empty resource":      {"a": {Resources: []string{""}}},
		"subresource":         {"a": {Resources: []string{"core/pods/status"}}},
		"unsupported kind":    {"a": {Resources: []string{"apps/no-such-kind"}}},
	} {
		if _, err := parseClusterSyncScopes(raw); err == nil {
			t.Errorf("accepted invalid scopes %q: %v", name, raw)
		}
	}
	scopes, err := parseClusterSyncScopes(config.ClusterSyncScopes{
		"a": {Resources: []string{"core/pods", "apps/replicasets", "core/nodes"}},
		"b": {Live: true},
	})
	if err != nil || len(scopes) != 2 || scopes["a"]["/pods"] != "watch" || scopes["a"]["/nodes"] != "polling" || len(scopes["b"]) != 0 || !slices.Equal(scopes["a"].resources(), []string{"apps/replicasets", "core/nodes", "core/pods"}) {
		t.Fatalf("parsed %v: %v", scopes, err)
	}
	if cachedResourceSyncTypes["/secrets"] == "" {
		t.Fatal("changed the default resource map")
	}
}

func newScopeTestService(t *testing.T, url string, ids ...string) *Services {
	t.Helper()
	d := newFixTestDB(t)
	fixMigrate(t, d, &db.TableSystemConfig{}, &db.TableCluster{}, &db.TableClusterSyncTask{}, &db.TableClusterSyncData{})
	createArchiveTable(t, d)
	s := &Services{DB: d, Cfg: &config.Config{}, Conf: sysconf.New(d)}
	for _, id := range ids {
		fixInsertCluster(t, d, id, id, url)
		if err := d.Model(&db.TableCluster{}).Where("id = ?", id).Updates(map[string]any{"cache_health_status": "ready", "import_status": "success"}).Error; err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { pkgcluster.Evict(id) })
	}
	t.Cleanup(func() { _ = s.StopWorkers(context.Background()) })
	return s
}

func assertScopeStatus(t *testing.T, s *Services, id, status, mode string, wantTasks int) *db.TableCluster {
	t.Helper()
	row := &db.TableCluster{}
	if err := s.DB.First(row, "id = ?", id).Error; err != nil {
		t.Fatal(err)
	}
	if derefStr(row.ImportStatus) != status || derefStr(row.CacheHealthStatus) != "ready" {
		t.Fatalf("unexpected status %s / %s", derefStr(row.ImportStatus), derefStr(row.CacheHealthStatus))
	}
	var tasks []db.TableClusterSyncTask
	if err := s.DB.Where("cluster_id = ?", id).Find(&tasks).Error; err != nil || len(tasks) != wantTasks {
		t.Fatalf("tasks=%d want=%d err=%v", len(tasks), wantTasks, err)
	}
	payload, err := s.kubuddyClusterPayload(row, tasks, nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	var res struct {
		Status struct {
			SyncMode      string
			SyncResources []string
			ImportStatus  string
		}
	}
	if err := json.Unmarshal(raw, &res); err != nil || res.Status.SyncMode != mode || res.Status.ImportStatus != status || !slices.Equal(res.Status.SyncResources, s.syncScopes[id].resources()) {
		t.Fatalf("bad cluster status: %s (%v)", raw, err)
	}
	return row
}

func TestClusterSyncScopeLiveOnly(t *testing.T) {
	var calls atomic.Int32
	srv := newFakeAPIServer(t, func(w http.ResponseWriter, r *http.Request) { calls.Add(1); http.NotFound(w, r) })
	id := helmShortUID()
	s := newScopeTestService(t, srv.URL, id)
	if err := s.refreshSyncTaskManager(&db.TableCluster{ID: id}, false); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.Create(&db.TableClusterSyncTask{ID: "denied", ClusterID: id, K8sAPIVersion: "v1", K8sResourceName: "pods", FullSyncStatus: "failed"}).Error; err != nil {
		t.Fatal(err)
	}
	raw := config.ClusterSyncScopes{id: {Live: true}}
	for range 2 {
		if err := s.ConfigureClusterSyncScopes(raw); err != nil {
			t.Fatal(err)
		}
		row := assertScopeStatus(t, s, id, "live", "live", 0)
		s.syncPendingClusters()
		if err := s.fullSyncCluster(row); err != nil {
			t.Fatal(err)
		}
		s.scheduleTemporarySync(id, "", "namespaces")
		if !s.incrementalSyncOnce(id, "denied", &cluster.CachedResourceConfig{Resource: "pods"}) {
			t.Fatal("did not stop stale loop")
		}
		s.restartSync(id)
		for _, scope := range []string{"all", "selected", "retryFailed"} {
			c := newFixCtx(http.MethodPost, "/api/cluster.kubuddy.cn/v4/cluster/"+id+"/restart-full-sync?scope="+scope)
			s.restartFullSync(context.Background(), c, &cluster.ClusterControllerRestartFullSyncReq{UID: id})
			if c.Response.StatusCode() != http.StatusConflict {
				t.Fatalf("accepted restart %s", scope)
			}
		}
		c := newFixCtx(http.MethodDelete, "/api/cluster.kubuddy.cn/v4/cluster")
		s.deleteClusterById(context.Background(), c, &cluster.ClusterControllerDeleteClusterByIdReq{UID: id})
		if c.Response.StatusCode() != http.StatusConflict {
			t.Fatal("allowed removal of a configured connection")
		}
	}
	if calls.Load() != 0 {
		t.Fatalf("live-only made %d cache requests", calls.Load())
	}
	if err := s.ConfigureClusterSyncScopes(nil); err != nil {
		t.Fatal(err)
	}
	assertScopeStatus(t, s, id, "importing", "", 0)
	if !s.syncAllowed(id, "", "secrets") || s.liveOnly(id) {
		t.Fatal("default policy did not resume")
	}
}

func TestClusterSyncScopeAtomic(t *testing.T) {
	s := newScopeTestService(t, "https://unused.invalid", "early", "late")
	fixInsertNamespaceCache(t, s.DB, "ns", "late", "", "namespaces", "demo")
	for _, raw := range []config.ClusterSyncScopes{
		{"early": {Live: true}, "unknown": {Live: true}},
		{"early": {Live: true}, "late": {Resources: []string{"core/pods"}}},
		{"late": {Live: true}},
	} {
		if err := s.ConfigureClusterSyncScopes(raw); err == nil {
			t.Fatal("expected unknown UID or incompatible cache to reject startup")
		}
		assertScopeStatus(t, s, "early", "success", "", 0)
		assertScopeStatus(t, s, "late", "success", "", 0)
		var count int64
		if err := s.DB.Model(&db.TableClusterSyncData{}).Count(&count).Error; err != nil || count != 1 {
			t.Fatal("lost existing cache")
		}
	}
}

func TestClusterSyncScopeSelected(t *testing.T) {
	var phase atomic.Int32
	var unexpected atomic.Int32
	srv := newFakeAPIServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/apis":
			_, _ = fmt.Fprint(w, `{"groups":[{"name":"apps","preferredVersion":{"groupVersion":"apps/v1"}},{"name":"extra.io","preferredVersion":{"groupVersion":"extra.io/v1"}}]}`)
		case "/apis/apps/v1":
			if phase.Load() == 2 {
				_, _ = fmt.Fprint(w, `{"resources":[]}`)
				return
			}
			_, _ = fmt.Fprint(w, `{"resources":[{"name":"replicasets","kind":"ReplicaSet"},{"name":"deployments","kind":"Deployment"}]}`)
		case "/api/v1":
			_, _ = fmt.Fprint(w, `{"resources":[{"name":"nodes","kind":"Node"},{"name":"secrets","kind":"Secret"}]}`)
		case "/apis/apps/v1/replicasets", "/api/v1/nodes":
			if phase.Load() == 1 && strings.HasSuffix(r.URL.Path, "/nodes") {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			_, _ = fmt.Fprint(w, `{"metadata":{"resourceVersion":"1"},"items":[]}`)
		default:
			unexpected.Add(1)
			http.NotFound(w, r)
		}
	})
	id := helmShortUID()
	other := helmShortUID()
	s := newScopeTestService(t, srv.URL, id, other)
	if err := s.DB.Create(&db.TableClusterSyncTask{ID: "obsolete", ClusterID: id, K8sAPIVersion: "v1", K8sResourceName: "secrets", FullSyncStatus: "failed"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.ConfigureClusterSyncScopes(config.ClusterSyncScopes{id: {Resources: []string{"core/nodes", "apps/replicasets"}}}); err != nil {
		t.Fatal(err)
	}
	row := assertScopeStatus(t, s, id, "importing", "selected", 0)
	assertScopeStatus(t, s, other, "success", "", 0)
	if !s.syncAllowed(other, "", "secrets") || s.syncAllowed(id, "", "secrets") {
		t.Fatal("policy leaked across connections")
	}
	for i, expected := range []string{"success", "failed", "failed", "success"} {
		phase.Store(int32(i))
		err := s.fullSyncCluster(row)
		if (err == nil) != (expected == "success") {
			t.Fatalf("phase %d: %v", i, err)
		}
		if i == 2 && !strings.Contains(err.Error(), "apps/replicasets") {
			t.Fatalf("missing discovery diagnostic %v", err)
		}
		row = assertScopeStatus(t, s, id, expected, "selected", 3)
		var manager db.TableClusterSyncTask
		if err := s.DB.First(&manager, "cluster_id = ? AND k8s_api_version = ?", id, mcpSyncTaskManagerVersion).Error; err != nil || manager.FullSyncStatus != expected {
			t.Fatalf("phase %d manager=%s err=%v", i, manager.FullSyncStatus, err)
		}
		if i == 1 {
			var task db.TableClusterSyncTask
			if err := s.DB.First(&task, "cluster_id = ? AND k8s_resource_name = ?", id, "nodes").Error; err != nil || task.FullSyncStatus != "failed" {
				t.Fatal("permission error hidden")
			}
		}
	}
	if unexpected.Load() > 0 {
		t.Errorf("made %d out-of-scope requests", unexpected.Load())
	}
}

func TestClusterSyncScopeDiagnostics(t *testing.T) {
	id, other := helmShortUID(), helmShortUID()
	srv := newFakeAPIServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/apis":
			_, _ = fmt.Fprint(w, `{"groups":[]}`)
		case "/api/v1":
			_, _ = fmt.Fprint(w, `{"resources":[{"name":"pods","kind":"Pod"}]}`)
		case "/api/v1/pods":
			_, _ = fmt.Fprint(w, `{"metadata":{"resourceVersion":"5"},"items":[]}`)
		default:
			http.NotFound(w, r)
		}
	})
	s := newScopeTestService(t, srv.URL, id, other)
	path := filepath.Join(t.TempDir(), "config.yaml")
	content := fmt.Sprintf("kubuddy:\n  cluster_sync_scopes:\n    %q:\n      - core/pods\n    %q: live\n", id, other)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil || len(cfg.ClusterSyncScopes) != 2 || !slices.Equal(cfg.ClusterSyncScopes[id].Resources, []string{"core/pods"}) || !cfg.ClusterSyncScopes[other].Live {
		t.Fatalf("yaml cluster_sync_scopes load failed: %v %+v", err, cfg)
	}
	if err := s.ConfigureClusterSyncScopes(cfg.ClusterSyncScopes); err != nil {
		t.Fatal(err)
	}
	task := db.TableClusterSyncTask{ID: "failed", ClusterID: id, K8sAPIVersion: "v1", K8sResourceName: "pods", K8sKind: "Pod", FullSyncStatus: "failed"}
	if err := s.DB.Create(&task).Error; err != nil {
		t.Fatal(err)
	}
	s.recordClusterSync(id, errors.New("before retry"))
	const diagPath = "/api/health.kubuddy.cn/v4/diagnostics/actions"
	c := newFixCtx(http.MethodPost, diagPath)
	diagOnly := mcpTestAuthority()
	diagOnly.Kubuddy["health.kubuddy.cn->diagnostics/actions"] = map[string]bool{"create": true, "update": true}
	s.diagnosticSyncRetry(c, id, diagOnly)
	if c.Response.StatusCode() != http.StatusForbidden {
		t.Fatal("diagnostic privileges alone scheduled a write")
	}
	c = newFixCtx(http.MethodPost, path)
	s.diagnosticSyncRetry(c, other, mcpTestAdmin())
	if c.Response.StatusCode() != http.StatusConflict {
		t.Fatal("diagnostic retry accepted for live-only connection")
	}
	retry := func(nothing bool) {
		t.Helper()
		c := newFixCtx(http.MethodPost, path)
		s.diagnosticSyncRetry(c, id, mcpTestAdmin())
		code, _, data := restartEnvelope(t, c)
		if code != http.StatusOK || !strings.Contains(data, fmt.Sprintf(`"nothingToDo":%t`, nothing)) {
			t.Fatalf("status %d data %s", code, data)
		}
	}
	retry(false)
	if s.clusterSyncFailing(id) || !s.clusterSyncDue(id, true) {
		t.Fatal("retry deferred by previous backoff")
	}
	var rebuilt db.TableClusterSyncTask
	if err := s.DB.First(&rebuilt, "cluster_id = ?", id).Error; err != nil || rebuilt.FullSyncStatus != "created" || rebuilt.K8sResourceName != "pods" {
		t.Fatal("did not rebuild the failed task")
	}

	var row db.TableCluster
	if err := s.DB.First(&row, "id = ?", id).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.fullSyncCluster(&row); err != nil {
		t.Fatal(err)
	}
	retry(true)
	if err := s.DB.Model(&db.TableClusterSyncTask{}).Where("cluster_id = ? AND k8s_resource_name = ?", id, "pods").Update("incremental_sync_status", "failed").Error; err != nil {
		t.Fatal(err)
	}
	retry(false)
}

func TestClusterSyncScopePing(t *testing.T) {
	var calls atomic.Int32
	var failed atomic.Bool
	srv := newFakeAPIServer(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		switch r.URL.Path {
		case "/api":
			_, _ = fmt.Fprint(w, `{"versions":["v1"]}`)
		case "/healthz":
			if failed.Load() {
				http.Error(w, "internal details", http.StatusForbidden)
				return
			}
			_, _ = fmt.Fprint(w, "ok")
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
			http.NotFound(w, r)
		}
	})
	id := helmShortUID()
	s := newScopeTestService(t, srv.URL, id)
	if err := s.ConfigureClusterSyncScopes(config.ClusterSyncScopes{id: {Live: true}}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []bool{true, false} {
		failed.Store(!want)
		c := newFixCtx(http.MethodPost, "/api/health.kubuddy.cn/v4/diagnostics/actions")
		c.Request.SetBodyString(fmt.Sprintf(`{"action":"cluster-ping","clusterId":"%s"}`, id))
		s.executeAction(context.Background(), c)
		code, _, data := restartEnvelope(t, c)
		if code != http.StatusOK || !strings.Contains(data, fmt.Sprintf(`"success":%t`, want)) || !strings.Contains(data, fmt.Sprintf(`"reachable":%t`, want)) || strings.Contains(data, "internal details") {
			t.Fatalf("unexpected probe: %d %s", code, data)
		}
	}
	if calls.Load() != 4 {
		t.Fatalf("made %d health calls", calls.Load())
	}
	assertScopeStatus(t, s, id, "live", "live", 0)
}
