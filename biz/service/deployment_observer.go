package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"sort"
	"time"

	"k8s.io/apimachinery/pkg/util/validation"

	"github.com/tuxbuddy/kubuddy-service/pkg/cluster"
	"github.com/tuxbuddy/kubuddy-service/pkg/db"
)

// DeploymentScope is provisioned by the operator. Request values never select
// a Kubernetes endpoint, a namespace, a workload or a container.
type DeploymentScope struct {
	ClusterID string            `json:"clusterId"`
	APIServer string            `json:"apiServer"`
	Namespace string            `json:"namespace"`
	Targets   map[string]string `json:"targets"` // Deployment name -> container name
	// ConfigMaps 是允许按名实时读取的 ConfigMap 白名单，必须与 resources 中的
	// configmaps 同时声明；未列出的名字一律拒绝。
	ConfigMaps []string `json:"configMaps,omitempty"`
	// Resources 必须显式列出 deployments，以及允许读取的关联资源。
	Resources []string `json:"resources"`
}

const MaxObserverTargets = 32

// MaxObserverConfigMaps 是单个授权允许实时读取的 ConfigMap 名称上限。
const MaxObserverConfigMaps = 32

// MaxObserverPodsPerDeployment 与 Deployment 核对视图的容量一致：单个目标
// 超过 100 个 Pod 即整次查询失败，不静默截断。
const MaxObserverPodsPerDeployment = 100

// observerRelatedResources lists the optional children of a deployment.
var observerRelatedResources = map[string]bool{"replicasets": true, "pods": true, "events": true, "services": true, "configmaps": true}

func (scope DeploymentScope) Valid() bool {
	u, err := url.Parse(scope.APIServer)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" ||
		u.Fragment != "" || u.ForceQuery || len(scope.ClusterID) > 36 || len(validation.IsDNS1123Label(scope.ClusterID)) != 0 ||
		len(validation.IsDNS1123Label(scope.Namespace)) != 0 || len(scope.Targets) == 0 || len(scope.Targets) > MaxObserverTargets {
		return false
	}
	for name, container := range scope.Targets {
		if len(validation.IsDNS1123Subdomain(name)) != 0 || len(validation.IsDNS1123Label(container)) != 0 {
			return false
		}
	}
	if len(scope.Resources) > 1+len(observerRelatedResources) {
		return false
	}
	seen := make(map[string]bool, len(scope.Resources))
	for _, resource := range scope.Resources {
		if seen[resource] || (resource != "deployments" && !observerRelatedResources[resource]) {
			return false
		}
		seen[resource] = true
	}
	if !seen["deployments"] {
		return false
	}
	if seen["configmaps"] != (len(scope.ConfigMaps) > 0) || len(scope.ConfigMaps) > MaxObserverConfigMaps {
		return false
	}
	seenConfigMaps := make(map[string]bool, len(scope.ConfigMaps))
	for _, name := range scope.ConfigMaps {
		if len(validation.IsDNS1123Subdomain(name)) != 0 || seenConfigMaps[name] {
			return false
		}
		seenConfigMaps[name] = true
	}
	return true
}

// AllowsResource only grants explicitly listed resources.
func (scope DeploymentScope) AllowsResource(resource string) bool {
	return slices.Contains(scope.Resources, resource)
}

// AllowsConfigMap reports whether name is explicitly whitelisted for a live read.
func (scope DeploymentScope) AllowsConfigMap(name string) bool {
	return scope.Valid() && scope.AllowsResource("configmaps") && slices.Contains(scope.ConfigMaps, name)
}

// Only these fields can cross the RPC boundary. In particular, never forward
// raw objects, pod specs, annotations, environment variables or secret refs.
type observedDeployment struct {
	Kind       string `json:"kind"`
	APIVersion string `json:"apiVersion"`
	Metadata   struct {
		Name              string     `json:"name"`
		Namespace         string     `json:"namespace"`
		UID               string     `json:"uid"`
		ResourceVersion   string     `json:"resourceVersion"`
		Generation        int64      `json:"generation"`
		DeletionTimestamp *time.Time `json:"deletionTimestamp,omitempty"`
	} `json:"metadata"`
	Spec struct {
		Replicas *int32 `json:"replicas"`
		Paused   bool   `json:"paused"`
		Template struct {
			Spec struct {
				Containers []observerContainer `json:"containers"`
			} `json:"spec"`
		} `json:"template"`
	} `json:"spec"`
	Status struct {
		ObservedGeneration  int64 `json:"observedGeneration"`
		Replicas            int32 `json:"replicas"`
		ReadyReplicas       int32 `json:"readyReplicas"`
		AvailableReplicas   int32 `json:"availableReplicas"`
		UpdatedReplicas     int32 `json:"updatedReplicas"`
		UnavailableReplicas int32 `json:"unavailableReplicas"`
		TerminatingReplicas int32 `json:"terminatingReplicas,omitempty"`
	} `json:"status"`
}

type observerContainer struct {
	Name  string `json:"name"`
	Image string `json:"image"`
}

type observedPod struct {
	Name        string `json:"name"`
	Ready       bool   `json:"ready"`
	Terminating bool   `json:"terminating"`
	ImageID     string `json:"imageID"`
	Image       string `json:"image"`
	Restarts    int32  `json:"restarts"`
}

// DeploymentObservation is a redacted ClusterCacheItem with a versioned
// runtime observation. The API server and cache are independent observations.
type DeploymentObservation struct {
	ID          string             `json:"id"`
	ClusterID   string             `json:"clusterId"`
	ClusterName string             `json:"clusterName"`
	HealthValue int32              `json:"healthValue"`
	Data        observedDeployment `json:"data"`
	Rollout     struct {
		Schema     int           `json:"schema"`
		SyncedAt   int64         `json:"syncedAt"`
		ObservedAt int64         `json:"observedAt"`
		Container  string        `json:"container"`
		Pods       []observedPod `json:"pods"`
	} `json:"rollout"`
}

var errObservation = errors.New("incomplete deployment observation")

// ObserveDeployments reads only the requested cache partition. A deleted or
// absent Deployment stays absent. Callers must check the complete target set.
func (s *Services) ObserveDeployments(ctx context.Context, scope DeploymentScope) ([]*DeploymentObservation, error) {
	if !scope.Valid() {
		return nil, errObservation
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	sample, err := s.readDeploymentCache(ctx, scope)
	if err != nil {
		return nil, err
	}
	if len(sample.views) == 0 {
		return sample.views, nil
	}
	client, owners, views := sample.client, sample.owners, sample.views
	if err := observeRuntime(ctx, client, scope.Namespace, owners); err != nil {
		return nil, err
	}
	now := time.Now().Unix()
	for _, view := range views {
		view.Rollout.ObservedAt = now
		sort.Slice(view.Rollout.Pods, func(i, j int) bool { return view.Rollout.Pods[i].Name < view.Rollout.Pods[j].Name })
	}
	return views, nil
}

type deploymentCache struct {
	views  []*DeploymentObservation
	owners map[string]*DeploymentObservation
	client *cluster.Client
}

// readDeploymentCache performs no Kubernetes calls. The full snapshot and
// single-workload tree use the same cluster checks and redaction rules.
func (s *Services) readDeploymentCache(ctx context.Context, scope DeploymentScope) (*deploymentCache, error) {
	database := s.DB.WithContext(ctx)
	var row db.TableCluster
	if err := database.Where("id = ?", scope.ClusterID).First(&row).Error; err != nil ||
		row.ID != scope.ClusterID || row.APIServerURL != scope.APIServer || row.APIServerSkipVerifyHostname ||
		row.ImportType != cluster.ImportTypeKubeconfig || derefStr(row.ImportStatus) != "success" || derefStr(row.CacheHealthStatus) != "ready" {
		return nil, errObservation
	}
	var task db.TableClusterSyncTask
	if err := database.Where("cluster_id = ? AND k8s_api_group = ? AND k8s_api_version = ? AND k8s_resource_name = ?",
		row.ID, "apps", "apps/v1", "deployments").First(&task).Error; err != nil || task.FullSyncStatus != "success" ||
		syncTaskIsFailed(&task) || task.SyncDegraded != 0 {
		return nil, errObservation
	}
	synced := syncLastSuccessEndTime(&task)
	if synced == nil {
		return nil, errObservation
	}
	if derefStr(task.IncrementalSyncStatus) == "processing" && task.IncrementalSyncCycleCount > 0 {
		synced = syncLater(synced, task.IncrementalSyncEndTime)
	}

	names := make([]string, 0, len(scope.Targets))
	for name := range scope.Targets {
		names = append(names, name)
	}
	var cache []db.TableClusterSyncData
	err := database.Where("cluster_id = ? AND cluster_sync_task_id = ? AND k8s_namespace = ? AND k8s_api_group = ? AND k8s_resource_name = ? AND k8s_name IN ? AND delete_time IS NULL", row.ID, task.ID, scope.Namespace, "apps", "deployments", names).
		Order("k8s_name ASC").Limit(len(names) + 1).Find(&cache).Error
	if err != nil || len(cache) > len(names) {
		return nil, errObservation
	}
	views := make([]*DeploymentObservation, 0, len(cache))
	owners := make(map[string]*DeploymentObservation, len(cache))
	seen := make(map[string]bool, len(cache))
	for i := range cache {
		item := &cache[i]
		view := &DeploymentObservation{ID: item.ID, ClusterID: row.ID, ClusterName: row.Name}
		if item.HealthValue != nil {
			view.HealthValue = int32(*item.HealthValue)
		}
		if item.K8sObjectContent == nil || len(*item.K8sObjectContent) > 3<<20 || json.Unmarshal([]byte(*item.K8sObjectContent), &view.Data) != nil {
			return nil, errObservation
		}
		meta := view.Data.Metadata
		container, ok := scope.Targets[meta.Name]
		if !ok || item.ClusterID != row.ID || item.K8sName != meta.Name || meta.Namespace != scope.Namespace || meta.UID == "" ||
			item.K8sUID != meta.UID || seen[meta.Name] || owners[meta.UID] != nil || meta.ResourceVersion == "" ||
			meta.ResourceVersion != derefStr(item.K8sResourceVersion) || view.Data.APIVersion != "apps/v1" || view.Data.Kind != "Deployment" {
			return nil, errObservation
		}
		redactContainers(&view.Data, container)
		view.Rollout.Schema = 1
		view.Rollout.Container = container
		view.Rollout.SyncedAt = synced.Unix()
		view.Rollout.Pods = []observedPod{}
		views = append(views, view)
		owners[meta.UID] = view
		seen[meta.Name] = true
	}
	if len(views) == 0 {
		return &deploymentCache{views: views, owners: owners}, nil
	}
	client, err := cluster.BuildClient(&row)
	if err != nil || client.TLSConfig == nil || client.TLSConfig.InsecureSkipVerify {
		return nil, errObservation
	}
	return &deploymentCache{views: views, owners: owners, client: client}, nil
}

func redactContainers(data *observedDeployment, container string) {
	filtered := make([]observerContainer, 0, 1)
	for _, c := range data.Spec.Template.Spec.Containers {
		if c.Name == container {
			filtered = append(filtered, c)
		}
	}
	data.Spec.Template.Spec.Containers = filtered
}
