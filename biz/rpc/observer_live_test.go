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

// Exercise the restricted RPC branch for live ConfigMap and Deployment reads.
func TestObserverLiveConfigMapAndDeployment(t *testing.T) {
	const deployment = `{"apiVersion":"apps/v1","kind":"Deployment","metadata":{"namespace":"work","name":"web","uid":"d-live-1","resourceVersion":"11","generation":4},"spec":{"replicas":3,"paused":false,"template":{"spec":{"containers":[{"name":"app","image":"demo:v1"}],"imagePullSecrets":[{"name":"regcred"}]}}},"status":{"observedGeneration":4,"replicas":3,"readyReplicas":3}}`
	const configMap = `{"apiVersion":"v1","kind":"ConfigMap","metadata":{"namespace":"work","name":"nexus-dev-preview","uid":"cm-1","resourceVersion":"9"},"data":{"preview.json":"{}"}}`
	var calls atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != http.MethodGet {
			t.Errorf("unexpected method %s", r.Method)
		}
		switch r.URL.Path {
		case "/apis/apps/v1/namespaces/work/deployments":
			if got := r.URL.Query().Get("fieldSelector"); got != "metadata.name=web" {
				t.Errorf("unexpected fieldSelector %q", got)
			}
			_, _ = fmt.Fprint(w, `{"kind":"DeploymentList","metadata":{"resourceVersion":"10"},"items":[`+deployment+`]}`)
		case "/api/v1/namespaces/work/configmaps/nexus-dev-preview":
			_, _ = fmt.Fprint(w, configMap)
		default:
			t.Errorf("outside authorized live path: %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	cfg, err := json.Marshal(cluster.KubeConfig{CertificateAuthorityData: base64.StdEncoding.EncodeToString(ca)})
	if err != nil {
		t.Fatal(err)
	}
	d, err := sqlitedrv.Open("file:" + t.Name() + "?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	pool, err := d.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	if err = d.AutoMigrate(&db.TableCluster{}); err != nil {
		t.Fatal(err)
	}
	ready, success := "ready", "success"
	row := db.TableCluster{ID: "reg-live", Name: "dev", APIServerURL: server.URL, ImportType: "kubeconfig", ImportSecretInfo: string(cfg), ImportStatus: &success, CacheHealthStatus: &ready}
	t.Cleanup(func() { cluster.Evict(row.ID) })
	if err = d.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	svc := New(&service.Services{DB: d, Cfg: &config.Config{}})
	token := "obs-" + strings.Repeat("a", 16) + "." + strings.Repeat("b", 64)
	digest := sha256.Sum256([]byte(token))
	ctx := metainfo.WithPersistentValue(t.Context(), rpcx.AccessKeyMetaKey, token)
	policy := func(resources, configMaps []string) []byte {
		t.Helper()
		scope := service.DeploymentScope{ClusterID: row.ID, APIServer: server.URL, Namespace: "work",
			Targets: map[string]string{"web": "app"}, ConfigMaps: configMaps, Resources: resources}
		raw, e := json.Marshal([]observerGrant{{TokenSHA256: hex.EncodeToString(digest[:]), Expires: time.Now().Add(time.Hour).Unix(), Scope: scope}})
		if e != nil {
			t.Fatal(e)
		}
		return raw
	}
	request := func(resource, group, name string, size int64) *gen.ListK8sObjectsReq {
		clusterID, page := row.ID, int64(1)
		req := &gen.ListK8sObjectsReq{ClusterId: &clusterID, ApiGroup: &group, Resource: &resource, PageNum: &page, PageSize: &size}
		if name != "" {
			req.Name = &name
		}
		return req
	}
	grant := policy([]string{"deployments", "configmaps"}, []string{"nexus-dev-preview"})

	resp, err := svc.observeDeployments(ctx, request("configmaps", "", "nexus-dev-preview", 1), grant)
	if err != nil {
		t.Fatal(err)
	}
	if resp == nil || resp.Total != 1 || resp.PageNum != 1 || resp.PageSize != 1 || len(resp.List) != 1 ||
		resp.List[0].Id != "cm-1" || resp.List[0].ClusterId != row.ID || resp.List[0].ClusterName != "dev" {
		t.Fatalf("unexpected configmap page: %+v", resp)
	}
	var cm service.ConfigMapObservation
	if err = json.Unmarshal([]byte(resp.List[0].PayloadJson), &cm); err != nil || cm.ConfigMap.Data["preview.json"] != "{}" ||
		cm.ConfigMap.Metadata.ResourceVersion != "9" || cm.ConfigMap.Metadata.UID != "cm-1" {
		t.Fatalf("unexpected configmap payload: %+v err=%v", cm, err)
	}

	resp, err = svc.observeDeployments(ctx, request("deployments", "apps", "web", 1), grant)
	if err != nil {
		t.Fatal(err)
	}
	if resp == nil || resp.Total != 1 || resp.PageNum != 1 || resp.PageSize != 1 || len(resp.List) != 1 || resp.List[0].Id != "d-live-1" {
		t.Fatalf("unexpected live deployment page: %+v", resp)
	}
	var dep service.LiveDeploymentObservation
	if err = json.Unmarshal([]byte(resp.List[0].PayloadJson), &dep); err != nil || dep.Deployment.Metadata.ResourceVersion != "11" ||
		dep.Deployment.Metadata.Generation != 4 || dep.Deployment.Spec.Replicas == nil || *dep.Deployment.Spec.Replicas != 3 ||
		len(dep.Deployment.Spec.Template.Spec.ImagePullSecrets) != 1 || dep.Deployment.Spec.Template.Spec.ImagePullSecrets[0].Name != "regcred" ||
		dep.Deployment.Status.ReadyReplicas != 3 {
		t.Fatalf("unexpected live deployment payload: %+v err=%v", dep, err)
	}

	// Denied requests must not reach the cluster.
	before := calls.Load()
	for _, tc := range []struct {
		name string
		req  *gen.ListK8sObjectsReq
		data []byte
	}{
		{"unlisted configmap", request("configmaps", "", "other", 1), grant},
		{"configmap group", request("configmaps", "apps", "nexus-dev-preview", 1), grant},
		{"configmap page size", request("configmaps", "", "nexus-dev-preview", 2), grant},
		{"configmap second page", func() *gen.ListK8sObjectsReq {
			r := request("configmaps", "", "nexus-dev-preview", 1)
			two := int64(2)
			r.PageNum = &two
			return r
		}(), grant},
		{"configmap without grant", request("configmaps", "", "nexus-dev-preview", 1), policy([]string{"deployments"}, nil)},
		{"unlisted deployment", request("deployments", "apps", "other", 1), grant},
		{"deployment list page for live name", request("deployments", "apps", "web", 32), grant},
		{"deployment wrong group", request("deployments", "", "web", 1), grant},
		{"deployment alive filter", func() *gen.ListK8sObjectsReq {
			r := request("deployments", "apps", "web", 1)
			dead := "dead"
			r.AliveType = &dead
			return r
		}(), grant},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp, e := svc.observeDeployments(ctx, tc.req, tc.data)
			if resp != nil {
				t.Fatal("response on denied read")
			}
			assertBizCode(t, e, CodeForbidden)
		})
	}
	if calls.Load() != before {
		t.Fatal("contacted cluster before authorization")
	}
	// A scope that lists ConfigMap names without the configmaps grant is invalid.
	if _, err = svc.observeDeployments(ctx, request("configmaps", "", "nexus-dev-preview", 1),
		policy([]string{"deployments"}, []string{"nexus-dev-preview"})); err == nil {
		t.Fatal("inconsistent configmap scope accepted")
	} else {
		assertBizCode(t, err, CodeUnauthorized)
	}
}
