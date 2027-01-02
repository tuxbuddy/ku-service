package service

import (
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/oekit/gormx/sqlitedrv"

	"github.com/tuxbuddy/kubuddy-service/pkg/cluster"
	"github.com/tuxbuddy/kubuddy-service/pkg/config"
	"github.com/tuxbuddy/kubuddy-service/pkg/db"
)

const liveDeploymentJSON = `{"apiVersion":"apps/v1","kind":"Deployment","metadata":{"namespace":"work","name":"web","uid":"dep-live-1","resourceVersion":"51","generation":7},"spec":{"replicas":3,"paused":false,"template":{"spec":{"containers":[{"name":"sidecar","image":"sidecar:v1"},{"name":"app","image":"demo:v1"}],"imagePullSecrets":[{"name":"regcred"}]}}},"status":{"observedGeneration":7,"replicas":3,"readyReplicas":3,"availableReplicas":3,"updatedReplicas":3,"unavailableReplicas":0}}`

const liveConfigMapJSON = `{"apiVersion":"v1","kind":"ConfigMap","metadata":{"namespace":"work","name":"nexus-dev-preview","uid":"cm-live-1","resourceVersion":"77"},"data":{"preview.json":"{\"version\":\"abc\"}","note":"keep"}}`

func TestObserveLiveDeploymentAndConfigMap(t *testing.T) {
	var calls atomic.Int32
	var mode atomic.Value
	mode.Store("ok")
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
			if got := r.URL.Query().Get("limit"); got != "200" {
				t.Errorf("unexpected limit %q", got)
			}
			_, _ = fmt.Fprint(w, `{"kind":"DeploymentList","metadata":{"resourceVersion":"10"},"items":[`+liveDeploymentJSON+`]}`)
		case "/api/v1/namespaces/work/configmaps/nexus-dev-preview":
			if mode.Load() == "wrong-name" {
				_, _ = fmt.Fprint(w, strings.Replace(liveConfigMapJSON, `"name":"nexus-dev-preview"`, `"name":"other"`, 1))
				return
			}
			if mode.Load() == "redirect" {
				http.Redirect(w, r, "https://elsewhere.test/", http.StatusFound)
				return
			}
			if mode.Load() == "missing-rv" {
				_, _ = fmt.Fprint(w, strings.Replace(liveConfigMapJSON, `,"resourceVersion":"77"`, "", 1))
				return
			}
			_, _ = fmt.Fprint(w, liveConfigMapJSON)
		default:
			t.Errorf("outside authorized live path: %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	kc, _ := json.Marshal(cluster.KubeConfig{CertificateAuthorityData: base64.StdEncoding.EncodeToString(ca)})
	d, err := sqlitedrv.Open(fmt.Sprintf("file:observer_live_%d?mode=memory&cache=shared", scopeDBSeq.Add(1)))
	if err != nil {
		t.Fatal(err)
	}
	pool, err := d.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pool.Close() }()
	if err = d.AutoMigrate(&db.TableCluster{}); err != nil {
		t.Fatal(err)
	}
	svc := &Services{DB: d, Cfg: &config.Config{}}
	ready, success := "ready", "success"
	row := db.TableCluster{ID: "live-cluster", Name: "dev", APIServerURL: server.URL, ImportType: "kubeconfig", ImportSecretInfo: string(kc), ImportStatus: &success, CacheHealthStatus: &ready}
	defer cluster.Evict(row.ID)
	if err = d.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	scope := DeploymentScope{ClusterID: row.ID, APIServer: server.URL, Namespace: "work",
		Targets:    map[string]string{"web": "app"},
		ConfigMaps: []string{"nexus-dev-preview"},
		Resources:  []string{"deployments", "configmaps"}}

	obs, err := svc.ObserveLiveDeployment(t.Context(), scope, "web")
	if err != nil {
		t.Fatal(err)
	}
	dep := obs.Deployment
	if obs.Schema != 1 || obs.ClusterID != row.ID || obs.ClusterName != "dev" || obs.ObservedAt <= 0 ||
		dep.Metadata.Name != "web" || dep.Metadata.Namespace != "work" || dep.Metadata.UID != "dep-live-1" ||
		dep.Metadata.ResourceVersion != "51" || dep.Metadata.Generation != 7 || dep.Spec.Replicas == nil || *dep.Spec.Replicas != 3 ||
		dep.Spec.Paused || len(dep.Spec.Template.Spec.Containers) != 1 || dep.Spec.Template.Spec.Containers[0].Name != "app" ||
		dep.Spec.Template.Spec.Containers[0].Image != "demo:v1" || len(dep.Spec.Template.Spec.ImagePullSecrets) != 1 ||
		dep.Spec.Template.Spec.ImagePullSecrets[0].Name != "regcred" || dep.Status.ObservedGeneration != 7 ||
		dep.Status.ReadyReplicas != 3 || dep.Kind != "Deployment" || dep.APIVersion != "apps/v1" {
		t.Fatalf("unexpected live deployment observation: %+v", obs)
	}
	raw, _ := json.Marshal(obs)
	if strings.Contains(string(raw), "sidecar") {
		t.Fatal("non-target container leaked into observation")
	}

	// Names outside the scope are rejected before any apiserver request.
	before := calls.Load()
	if _, err = svc.ObserveLiveDeployment(t.Context(), scope, "other"); err == nil {
		t.Fatal("unlisted Deployment accepted")
	}
	if _, err = svc.ObserveConfigMap(t.Context(), scope, "other"); err == nil {
		t.Fatal("unlisted ConfigMap accepted")
	}
	if calls.Load() != before {
		t.Fatal("contacted apiserver for an unauthorized name")
	}

	cm, err := svc.ObserveConfigMap(t.Context(), scope, "nexus-dev-preview")
	if err != nil {
		t.Fatal(err)
	}
	if cm.Schema != 1 || cm.ClusterID != row.ID || cm.ClusterName != "dev" || cm.ObservedAt <= 0 ||
		cm.ConfigMap.Kind != "ConfigMap" || cm.ConfigMap.APIVersion != "v1" || cm.ConfigMap.Metadata.UID != "cm-live-1" ||
		cm.ConfigMap.Metadata.ResourceVersion != "77" || cm.ConfigMap.Metadata.Name != "nexus-dev-preview" ||
		cm.ConfigMap.Metadata.Namespace != "work" || cm.ConfigMap.Data["preview.json"] != `{"version":"abc"}` || cm.ConfigMap.Data["note"] != "keep" {
		t.Fatalf("unexpected configmap observation: %+v", cm)
	}

	for _, bad := range []string{"wrong-name", "redirect", "missing-rv"} {
		mode.Store(bad)
		if _, err = svc.ObserveConfigMap(t.Context(), scope, "nexus-dev-preview"); err == nil {
			t.Fatalf("invalid apiserver response accepted: %s", bad)
		}
	}
	mode.Store("ok")

	// A whitelist without the resource grant is not a valid scope.
	noGrant := scope
	noGrant.Resources = []string{"deployments"}
	if _, err = svc.ObserveConfigMap(t.Context(), noGrant, "nexus-dev-preview"); err == nil {
		t.Fatal("configmap read accepted without the configmaps grant")
	}
}

func TestObserverConfigMapScopeValidation(t *testing.T) {
	base := func() DeploymentScope {
		return DeploymentScope{ClusterID: "c1", APIServer: "https://cluster.test", Namespace: "ns",
			Targets: map[string]string{"api": "app"}, Resources: []string{"deployments"}}
	}
	if !base().Valid() {
		t.Fatal("legacy deployment-only scope rejected")
	}
	valid := base()
	valid.Resources = []string{"deployments", "configmaps"}
	valid.ConfigMaps = []string{"nexus-dev-preview", "other.config"}
	if !valid.Valid() || !valid.AllowsConfigMap("nexus-dev-preview") || valid.AllowsConfigMap("not-listed") {
		t.Fatal("valid configmap scope rejected")
	}
	many := base()
	many.Resources = []string{"deployments", "configmaps"}
	for i := range MaxObserverConfigMaps + 1 {
		many.ConfigMaps = append(many.ConfigMaps, fmt.Sprintf("cm-%d", i))
	}
	for name, scope := range map[string]DeploymentScope{
		"grant without names": func() DeploymentScope { s := base(); s.Resources = []string{"deployments", "configmaps"}; return s }(),
		"names without grant": func() DeploymentScope { s := base(); s.ConfigMaps = []string{"cm"}; return s }(),
		"invalid name": func() DeploymentScope {
			s := base()
			s.Resources = []string{"deployments", "configmaps"}
			s.ConfigMaps = []string{"Bad_Name"}
			return s
		}(),
		"duplicate name": func() DeploymentScope {
			s := base()
			s.Resources = []string{"deployments", "configmaps"}
			s.ConfigMaps = []string{"cm", "cm"}
			return s
		}(),
		"too many names": many,
	} {
		if scope.Valid() {
			t.Fatalf("invalid scope accepted: %s", name)
		}
	}
}
