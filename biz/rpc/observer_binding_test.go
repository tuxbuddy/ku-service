package rpc

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bytedance/gopkg/cloud/metainfo"
	"github.com/oekit/gormx/sqlitedrv"

	"github.com/tuxbuddy/kubuddy-service/biz/service"
	gen "github.com/tuxbuddy/kubuddy-service/kitex_gen/kubuddyrpc"
	"github.com/tuxbuddy/kubuddy-service/pkg/cluster"
	"github.com/tuxbuddy/kubuddy-service/pkg/config"
	"github.com/tuxbuddy/kubuddy-service/pkg/db"
	"github.com/tuxbuddy/kubuddy-service/rpcx"
)

// Exercise the restricted RPC branch with its real policy parser, cached root
// and TLS client. This test never signs a cross-product reference.
func TestObserverIdentityBoundary(t *testing.T) {
	const deployment = `{"apiVersion":"apps/v1","kind":"Deployment","metadata":{"namespace":"work","name":"web","uid":"d-1","resourceVersion":"11","generation":1},"spec":{"replicas":1,"template":{"spec":{"containers":[{"name":"app","image":"demo:v1"}]}}}}`
	const replica = `{"metadata":{"namespace":"work","name":"web-rs","uid":"r-1","ownerReferences":[{"apiVersion":"apps/v1","kind":"Deployment","name":"web","uid":"d-1","controller":true}]}}`
	const pod = `{"metadata":{"namespace":"work","name":"web-pod","uid":"p-1","ownerReferences":[{"apiVersion":"apps/v1","kind":"ReplicaSet","name":"web-rs","uid":"r-1","controller":true}]},"spec":{"nodeName":"node-a","containers":[{"name":"app","image":"demo:v1"}]},"status":{"phase":"Running","containerStatuses":[{"name":"app","containerID":"runtime://private"}]}}`
	var mode atomic.Value
	mode.Store("normal")
	var calls atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != http.MethodGet || r.URL.Query().Get("limit") == "" {
			t.Errorf("unexpected observer request %s %s", r.Method, r.URL.Path)
		}
		var kind, item string
		switch r.URL.Path {
		case "/apis/apps/v1/namespaces/work/deployments":
			kind, item = "Deployment", deployment
			if mode.Load() == "new-root" {
				item = strings.Replace(item, "d-1", "d-2", 1)
			}
		case "/apis/apps/v1/namespaces/work/replicasets":
			kind, item = "ReplicaSet", replica
		case "/api/v1/namespaces/work/pods":
			kind, item = "Pod", pod
			switch mode.Load() {
			case "new-pod":
				item = strings.NewReplacer("p-1", "p-2", "node-a", "node-b").Replace(item)
			case "missing-uid":
				item = strings.Replace(item, "p-1", "", 1)
			case "other-owner":
				item = strings.Replace(item, "r-1", "r-2", 1)
			}
		case "/api/v1/namespaces/work/services":
			kind = "Service"
		default:
			t.Errorf("outside read scope: %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		_, _ = fmt.Fprintf(w, `{"kind":"%sList","metadata":{"resourceVersion":"11"},"items":[%s]}`, kind, item)
	}))
	defer server.Close()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	d, err := sqlitedrv.Open("file:" + t.Name() + "?mode=memory&cache=shared")
	must(err)
	pool, err := d.DB()
	must(err)
	t.Cleanup(func() { must(pool.Close()) })
	must(d.AutoMigrate(&db.TableCluster{}, &db.TableClusterSyncTask{}, &db.TableClusterSyncData{}))
	svc := New(&service.Services{DB: d, Cfg: &config.Config{}})
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	cfg, err := json.Marshal(cluster.KubeConfig{CertificateAuthorityData: base64.StdEncoding.EncodeToString(ca)})
	must(err)
	seed := func(id string) {
		t.Helper()
		ready, success, ns, rv, raw := "ready", "success", "work", "11", deployment
		now := time.Now()
		must(d.Create(&db.TableCluster{ID: id, Name: "identical", APIServerURL: server.URL, ImportType: "kubeconfig", ImportSecretInfo: string(cfg), ImportStatus: &success, CacheHealthStatus: &ready}).Error)
		t.Cleanup(func() { cluster.Evict(id) })
		must(d.Create(&db.TableClusterSyncTask{ID: "task-" + id, ClusterID: id, K8sAPIGroup: "apps", K8sAPIVersion: "apps/v1", K8sKind: "Deployment", K8sResourceName: "deployments", FullSyncStatus: success, FullSyncEndTime: &now}).Error)
		must(d.Create(&db.TableClusterSyncData{ID: "cache-" + id, ClusterID: id, ClusterSyncTaskID: "task-" + id, K8sNamespace: &ns, K8sAPIGroup: "apps", K8sAPIVersion: "apps/v1", K8sKind: "Deployment", K8sResourceName: "deployments", K8sName: "web", K8sUID: "d-1", K8sResourceVersion: &rv, K8sObjectContent: &raw}).Error)
	}
	seed("reg-1")
	token := "obs-" + strings.Repeat("a", 16) + "." + strings.Repeat("b", 64)
	digest := sha256.Sum256([]byte(token))
	ctx := metainfo.WithPersistentValue(t.Context(), rpcx.AccessKeyMetaKey, token)
	policy := func(id string, resources []string) []byte {
		t.Helper()
		scope := service.DeploymentScope{ClusterID: id, APIServer: server.URL, Namespace: "work", Targets: map[string]string{"web": "app"}, Resources: resources}
		raw, e := json.Marshal([]observerGrant{{TokenSHA256: hex.EncodeToString(digest[:]), Expires: time.Now().Add(time.Hour).Unix(), Scope: scope}})
		must(e)
		return raw
	}
	full := []string{"deployments", "replicasets", "pods", "services"}
	grant := policy("reg-1", full)
	observe := func(id, name string, data []byte, want int32) *service.WorkloadTreeObservation {
		t.Helper()
		group, resource, one := "apps", "workloadtrees", int64(1)
		req := &gen.ListK8sObjectsReq{ClusterId: &id, Name: &name, ApiGroup: &group, Resource: &resource, PageNum: &one, PageSize: &one}
		before := calls.Load()
		resp, e := svc.observeDeployments(ctx, req, data)
		if want != 0 {
			assertBizCode(t, e, want)
			if resp != nil {
				t.Fatal("response on denied/incomplete read")
			}
			if (want == CodeUnauthorized || want == CodeForbidden) && before != calls.Load() {
				t.Fatal("contacted cluster before authorization")
			}
			return nil
		}
		must(e)
		if resp == nil || len(resp.List) != 1 || resp.List[0].ClusterId != id {
			t.Fatal("wrong partition")
		}
		raw := resp.List[0].PayloadJson
		if strings.Contains(raw, "runtime://private") || strings.Contains(raw, token) {
			t.Fatal("unexpected private field")
		}
		var tree service.WorkloadTreeObservation
		must(json.Unmarshal([]byte(raw), &tree))
		if tree.Root == nil || tree.Root.ClusterID != id || tree.Root.Data.Metadata.Namespace != "work" ||
			tree.Root.Data.Metadata.UID != "d-1" || tree.Live.Metadata.UID != "d-1" || tree.Root.Rollout.ObservedAt <= 0 ||
			tree.Root.Rollout.SyncedAt <= 0 || len(tree.ReplicaSets) != 1 || tree.ReplicaSets[0].UID != "r-1" ||
			tree.ReplicaSets[0].DeploymentUID != "d-1" {
			t.Fatal("incomplete owner or time evidence")
		}
		return &tree
	}
	checkPod := func(tree *service.WorkloadTreeObservation, id, node string) {
		t.Helper()
		if len(tree.Pods) != 1 {
			t.Fatal("expected one authorized Pod")
		}
		p := tree.Pods[0]
		if p.Name != "web-pod" || p.UID != id || p.NodeName != node || p.ReplicaSetUID != "r-1" || p.DeploymentUID != "d-1" || p.ClusterID != tree.Root.ClusterID {
			t.Fatal("wrong Pod identity")
		}
	}
	checkPod(observe("reg-1", "web", grant, 0), "p-1", "node-a")
	observe("reg-1", "web", policy("reg-1", []string{"deployments"}), CodeForbidden)
	observe("reg-1", "unlisted", grant, CodeForbidden)
	observe("reg-1", "web", nil, CodeUnauthorized)
	if _, e := svc.ListClusters(ctx, &gen.ListClustersReq{}); e == nil {
		t.Fatal("observer promoted to general reader")
	} else {
		assertBizCode(t, e, CodeForbidden)
	}
	mode.Store("new-pod")
	checkPod(observe("reg-1", "web", grant, 0), "p-2", "node-b")
	mode.Store("other-owner")
	if tree := observe("reg-1", "web", grant, 0); len(tree.Pods) != 0 || len(tree.Root.Rollout.Pods) != 0 {
		t.Fatal("joined on name despite different owner UID")
	}
	for _, m := range []string{"new-root", "missing-uid"} {
		mode.Store(m)
		observe("reg-1", "web", grant, CodeInternal)
	}
	// Same display name, same TLS peer and identical resource UIDs. A new
	// registration still needs an explicit grant for its own local identifier.
	mode.Store("normal")
	must(d.Unscoped().Where("id = ?", "reg-1").Delete(&db.TableCluster{}).Error)
	seed("reg-2")
	observe("reg-1", "web", grant, CodeInternal)
	observe("reg-2", "web", grant, CodeForbidden)
	checkPod(observe("reg-2", "web", policy("reg-2", full), 0), "p-1", "node-a")
}
