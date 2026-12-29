package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/oekit/gormx/sqlitedrv"

	"github.com/tuxbuddy/kubuddy-service/pkg/cluster"
	"github.com/tuxbuddy/kubuddy-service/pkg/config"
	"github.com/tuxbuddy/kubuddy-service/pkg/db"
)

func TestAggregateTreeConsistencyAndCost(t *testing.T) {
	var calls, mode atomic.Int32
	liveItem := `{"metadata":{"namespace":"work","name":"web","uid":"dep1","generation":5,"resourceVersion":"1","annotations":{"omit":"sensitive"}},"spec":{"replicas":1,"template":{"spec":{"containers":[{"name":"app","image":"demo:v1","env":[{"value":"sensitive"}]},{"name":"sidecar","image":"sensitive"}]}}}}`
	live := strings.Replace(workloadDeployments, `{"metadata":{"namespace":"work","name":"web","uid":"dep1"}}`, liveItem, 1)

	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Query().Get("limit") == "" {
			t.Errorf("unbounded or non-read request: %s", r.Method)
		}
		calls.Add(1)
		switch r.URL.Path {
		case "/apis/apps/v1/namespaces/work/deployments":
			payload := live
			switch mode.Load() {
			case 1:
				payload = strings.Replace(payload, "dep1", "recreated", 1)
			case 2:
				payload = strings.Replace(payload, liveItem, liveItem+","+strings.Replace(liveItem, "dep1", "other-uid", 1), 1)
			case 3:
				payload = strings.Replace(payload, `"app"`, `"wrong"`, 1)
			case 4:
				if r.URL.Query().Get("continue") == "" {
					payload = `{"kind":"DeploymentList","metadata":{"resourceVersion":"10","continue":"next page"},"items":[]}`
				} else if r.URL.Query().Get("continue") != "next page" {
					t.Error("lost continuation")
				}
			case 5:
				if r.URL.Query().Get("continue") == "" {
					payload = `{"kind":"DeploymentList","metadata":{"resourceVersion":"11","continue":"next"},"items":[]}`
				}
			}
			_, _ = fmt.Fprint(w, payload)
		case "/apis/apps/v1/namespaces/work/replicasets":
			if strings.Contains(r.Header.Get("Accept"), "PartialObjectMetadataList") {
				_, _ = fmt.Fprint(w, strings.Replace(workloadSets, "ReplicaSetList", "PartialObjectMetadataList", 1))
			} else {
				_, _ = fmt.Fprint(w, workloadSets)
			}
		case "/api/v1/namespaces/work/pods":
			_, _ = fmt.Fprint(w, workloadPods)
		case "/api/v1/namespaces/work/events":
			_, _ = fmt.Fprint(w, workloadEvents)
		case "/api/v1/namespaces/work/services":
			_, _ = fmt.Fprint(w, workloadServices)
		default:
			t.Errorf("unexpected request path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer upstream.Close()
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: upstream.Certificate().Raw})
	kc, _ := json.Marshal(cluster.KubeConfig{CertificateAuthorityData: base64.StdEncoding.EncodeToString(ca)})
	d, err := sqlitedrv.Open(fmt.Sprintf("file:observer_%d?mode=memory&cache=shared", scopeDBSeq.Add(1)))
	if err != nil {
		t.Fatal(err)
	}
	pool, err := d.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pool.Close() }()
	if err = d.AutoMigrate(&db.TableCluster{}, &db.TableClusterSyncTask{}, &db.TableClusterSyncData{}); err != nil {
		t.Fatal(err)
	}
	svc := &Services{DB: d, Cfg: &config.Config{}}
	ready, success := "ready", "success"
	c := db.TableCluster{ID: "observer-cluster", Name: "dev", APIServerURL: upstream.URL, ImportType: "kubeconfig", ImportSecretInfo: string(kc), ImportStatus: &success, CacheHealthStatus: &ready}
	defer cluster.Evict(c.ID)
	if err = d.Create(&c).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	task := db.TableClusterSyncTask{ID: "t1", ClusterID: c.ID, K8sAPIGroup: "apps", K8sAPIVersion: "apps/v1", K8sKind: "Deployment", K8sResourceName: "deployments", FullSyncStatus: success, FullSyncEndTime: &now}
	if err = d.Create(&task).Error; err != nil {
		t.Fatal(err)
	}
	for i, pair := range [][2]string{{"work", "web"}, {"other", "web"}, {"work", "web-copy"}} {
		ns, name := pair[0], pair[1]
		raw := json.RawMessage(fmt.Sprintf(`{"metadata":{"uid":"dep%d","resourceVersion":"1","generation":5,"name":%q,"namespace":%q,"annotations":{"omit":"sensitive"}},"spec":{"replicas":1,"template":{"spec":{"containers":[{"name":"app","image":"demo:v1","env":[{"name":"value","value":"sensitive"}]},{"name":"sidecar","image":"sensitive"}]}}}}`, i+1, name, ns))
		var obj map[string]any
		if err = json.Unmarshal(raw, &obj); err != nil {
			t.Fatal(err)
		}
		if _, err = svc.saveSyncDataItemObj(raw, obj, &c, task.ID, "deployments", "apps/v1", "Deployment"); err != nil {
			t.Fatal(err)
		}
	}
	scope := DeploymentScope{ClusterID: c.ID, APIServer: upstream.URL, Namespace: "work", Targets: map[string]string{"web": "app"}, Resources: []string{"deployments"}}

	scope.Resources = []string{"deployments", "replicasets", "pods", "services", "events"}
	ctx := t.Context()
	var counts []int32
	checkpoint := func(label string, n int, err error) {
		t.Helper()
		if err != nil || n == 0 {
			t.Fatalf("%s n=%d err=%v", label, n, err)
		}
		x := calls.Swap(0)
		t.Logf("%s %d rows, %d Kubernetes LISTs", label, n, x)
		counts = append(counts, x)
	}
	dps, err := svc.ObserveDeployments(ctx, scope)
	checkpoint("tree / snapshot", len(dps), err)
	rs, err := svc.ObserveReplicaSets(ctx, scope, "")
	checkpoint("tree / sets", len(rs), err)
	pods, err := svc.ObservePods(ctx, scope, "")
	checkpoint("tree / pods", len(pods), err)
	svcs, err := svc.ObserveServices(ctx, scope, "")
	checkpoint("tree / services", len(svcs), err)
	h, err := svc.ObserveReplicaSets(ctx, scope, "")
	checkpoint("history / sets", len(h), err)
	events, err := svc.ObserveEvents(ctx, scope, "")
	checkpoint("events", len(events), err)
	tree := counts[0] + counts[1] + counts[2] + counts[3]
	t.Logf("one page per collection, one target. tree=%d history=%d events=%d combined=%d", tree, counts[4], counts[5], tree+counts[4]+counts[5])

	if tree != 11 || counts[4] != 2 || counts[5] != 4 {
		t.Fatal("baseline changed", counts)
	}
	if events[0].DeploymentUID != "dep1" || events[0].InvolvedUID != "p1" {
		t.Fatal("event identity lost")
	}
	onlyEvents := scope
	onlyEvents.Resources = []string{"deployments", "events"}
	page, err := svc.ObserveWorkloadEvents(ctx, onlyEvents, "web")
	if err != nil || page.DeploymentUID != "dep1" || len(page.Events) != 2 || page.Events[0].DeploymentUID != "dep1" || page.SyncedAt <= 0 || page.ObservedAt <= 0 {
		t.Fatalf("scoped event identity: %v", err)
	}
	checkpoint("events / scoped", len(page.Events), err)
	if counts[len(counts)-1] != 4 {
		t.Fatal("scoped event costs")
	}
	if _, err := svc.ObserveWorkloadTree(ctx, onlyEvents, "web"); err == nil {
		t.Fatal("events authorized a tree")
	}
	mode.Store(1)
	if _, err := svc.ObserveWorkloadEvents(ctx, onlyEvents, "web"); err == nil {
		t.Fatal("event sample crossed a deployment recreation")
	}
	calls.Store(0)
	mode.Store(0)
	for _, test := range []struct{ mode, want int32 }{{0, 4}, {4, 5}} {
		mode.Store(test.mode)
		got, err := svc.ObserveWorkloadTree(ctx, scope, "web")
		if err != nil {
			t.Fatal(err)
		}
		if cost := calls.Swap(0); cost != test.want {
			t.Fatalf("LIST=%d want %d", cost, test.want)
		}
		t.Logf("aggregate tree + retained revisions: %d LISTs", test.want)
		if got.Schema != 1 || got.Root.Data.Metadata.UID != "dep1" || got.Live.Metadata.UID != "dep1" || len(got.Root.Rollout.Pods) != 1 ||
			len(got.ReplicaSets) != 1 || got.ReplicaSets[0].DeploymentUID != "dep1" || len(got.Pods) != 1 || got.Pods[0].ReplicaSetUID != "rs1" ||
			got.Pods[0].DeploymentUID != "dep1" || len(got.Services) != 1 || got.Services[0].UID != "svc1" {
			t.Fatal("invalid owner graph")
		}
		raw, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		for _, invalid := range []string{"sidecar", "sensitive", "secret", "shared", "tier", "other-1", "lookalike", "foreign workload"} {
			if strings.Contains(string(raw), invalid) {
				t.Fatal("forbidden field in projection", invalid)
			}
		}
	}
	for _, n := range []int32{1, 2, 3, 5} {
		mode.Store(n)
		if tree, err := svc.ObserveWorkloadTree(ctx, scope, "web"); err == nil || tree != nil {
			t.Fatalf("invalid identity or page accepted (mode %d)", n)
		}
	}
	calls.Store(0)
	mode.Store(0)
	for _, resource := range []string{"replicasets", "pods", "services"} {
		denied := scope
		denied.Resources = nil
		for _, r := range scope.Resources {
			if r != resource {
				denied.Resources = append(denied.Resources, r)
			}
		}
		if got, err := svc.ObserveWorkloadTree(ctx, denied, "web"); err == nil || got != nil {
			t.Fatalf("scope without %s accepted", resource)
		}
	}
	for _, name := range []string{"", "we", "other", "web-copy"} {
		if got, err := svc.ObserveWorkloadTree(ctx, scope, name); err == nil || got != nil {
			t.Fatal("ungranted name", name)
		}
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if got, err := svc.ObserveWorkloadTree(cancelled, scope, "web"); err == nil || got != nil {
		t.Fatal("cancel ignored")
	}
	if calls.Load() != 0 {
		t.Fatal("denied requests reached cluster")
	}
}

func TestEventMessageFitsWireLimit(t *testing.T) {
	for _, text := range []string{strings.Repeat("a", 4096), strings.Repeat("b", 4100), strings.Repeat("事", 1500)} {
		got := clipObservedText(text, maxObservedEventMessage)
		if len(got) > 4096 || !utf8.ValidString(got) || (len(text) <= 4096 && text != got) || (len(text) > 4096 && !strings.HasSuffix(got, "…")) {
			t.Fatal("invalid event truncation", len(got))
		}
	}
}
