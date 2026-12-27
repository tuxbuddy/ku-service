package service

import (
	"context"
	"net/url"
	"slices"
	"time"

	"github.com/yi-nology/kubuddy-service/pkg/cluster"
)

// WorkloadTreeObservation is one bounded, redacted observation. Root is the
// synchronized Deployment with a live Pod sample. Live is the separately
// read Deployment. Cross-kind lists do not constitute an atomic snapshot.
type WorkloadTreeObservation struct {
	Schema      int                      `json:"schema"`
	Root        *DeploymentObservation   `json:"root"`
	Live        observedDeployment       `json:"live"`
	ReplicaSets []*ReplicaSetObservation `json:"replicaSets"`
	Pods        []*PodObservation        `json:"pods"`
	Services    []*ServiceObservation    `json:"services"`
}

// AllowsTree narrows a grant to exactly one named workload. Tree access is
// the intersection of existing grants, never a new implicit permission.
func (scope DeploymentScope) AllowsTree(name string) bool {
	return scope.Valid() && scope.Targets[name] != "" && scope.AllowsResource("replicasets") &&
		scope.AllowsResource("pods") && scope.AllowsResource("services")
}

func (s *Services) ObserveWorkloadTree(ctx context.Context, scope DeploymentScope, name string) (*WorkloadTreeObservation, error) {
	if !scope.AllowsTree(name) {
		return nil, errObservation
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	sample, err := s.readWorkloadRoot(ctx, scope, name)
	if err != nil {
		return nil, err
	}
	cli, root := sample.client, sample.cached
	sets, byUID, err := observedReplicaSets(ctx, cli, scope.Namespace, sample.owners, "")
	if err != nil {
		return nil, err
	}
	var selectors podSelectors
	pods, err := readObservedPods(ctx, cli, scope.Namespace, scope.Targets, byUID, "", &selectors)
	if err != nil {
		return nil, err
	}
	services, err := servicesForPods(ctx, cli, scope.Namespace, &selectors, "")
	if err != nil || ctx.Err() != nil {
		return nil, errObservation
	}
	sets = slices.DeleteFunc(sets, func(s *observedReplicaSet) bool { return s.DeploymentName != name })
	pods = slices.DeleteFunc(pods, func(p *observedPodView) bool { return p.DeploymentName != name })
	services = slices.DeleteFunc(services, func(s *observedService) bool { return !slices.Contains(s.DeploymentNames, name) })
	for _, p := range pods {
		root.Rollout.Pods = append(root.Rollout.Pods, p.Runtime)
	}
	return &WorkloadTreeObservation{
		Schema: 1, Root: root, Live: sample.live,
		ReplicaSets: projectReplicaSets(root.ClusterID, root.ClusterName, sets),
		Pods:        projectPods(root.ClusterID, root.ClusterName, pods),
		Services:    projectServices(root.ClusterID, root.ClusterName, services),
	}, nil
}

type workloadRoot struct {
	client *cluster.Client
	cached *DeploymentObservation
	live   observedDeployment
	owners map[string]string
}

func (s *Services) readWorkloadRoot(ctx context.Context, scope DeploymentScope, name string) (*workloadRoot, error) {
	narrowed := scope
	narrowed.Targets = map[string]string{name: scope.Targets[name]}
	cache, err := s.readDeploymentCache(ctx, narrowed)
	if err != nil || len(cache.views) != 1 {
		return nil, errObservation
	}
	root := cache.views[0]
	if !usableTreeRoot(&root.Data, scope.Targets[name]) {
		return nil, errObservation
	}
	// Timestamp the oldest live read, so slow lists cannot refresh a stale sample.
	root.Rollout.ObservedAt = time.Now().Unix()
	live, owners, err := treeDeployments(ctx, cache.client, scope, name)
	if err != nil || live.Metadata.UID != root.Data.Metadata.UID {
		return nil, errObservation
	}
	return &workloadRoot{client: cache.client, cached: root, live: live, owners: owners}, nil
}

// WorkloadEventObservation binds even an empty event list to the live
// Deployment. The event grant alone must never expose the tree or Pod spec.
type WorkloadEventObservation struct {
	Schema        int                 `json:"schema"`
	ClusterID     string              `json:"clusterId"`
	ClusterName   string              `json:"clusterName"`
	Namespace     string              `json:"namespace"`
	Name          string              `json:"name"`
	DeploymentUID string              `json:"deploymentUID"`
	Container     string              `json:"container"`
	SyncedAt      int64               `json:"syncedAt"`
	ObservedAt    int64               `json:"observedAt"`
	Events        []*EventObservation `json:"events"`
}

// ObserveWorkloadEvents uses four bounded collections irrespective of whether
// the consumer opened the tree. The server resolves owners for each request.
func (s *Services) ObserveWorkloadEvents(ctx context.Context, scope DeploymentScope, name string) (*WorkloadEventObservation, error) {
	if !scope.Valid() || scope.Targets[name] == "" || !scope.AllowsResource("events") {
		return nil, errObservation
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	scope.Targets = map[string]string{name: scope.Targets[name]}
	sample, err := s.readWorkloadRoot(ctx, scope, name)
	if err != nil {
		return nil, err
	}
	root := sample.cached
	events, err := readRelatedEvents(ctx, sample.client, scope, root.ClusterID, root.ClusterName, sample.owners, "")
	if err != nil || ctx.Err() != nil {
		return nil, errObservation
	}
	return &WorkloadEventObservation{Schema: 1, ClusterID: root.ClusterID, ClusterName: root.ClusterName, Namespace: scope.Namespace, Name: name,
		DeploymentUID: sample.live.Metadata.UID, Container: scope.Targets[name], SyncedAt: root.Rollout.SyncedAt, ObservedAt: root.Rollout.ObservedAt, Events: events}, nil
}

func usableTreeRoot(d *observedDeployment, container string) bool {
	c := d.Spec.Template.Spec.Containers
	return d.Metadata.UID != "" && d.Metadata.ResourceVersion != "" && d.Metadata.Generation > 0 &&
		d.Metadata.DeletionTimestamp == nil && d.Spec.Replicas != nil && *d.Spec.Replicas >= 0 &&
		len(c) == 1 && c[0].Name == container && c[0].Image != ""
}

func treeDeployments(ctx context.Context, cli *cluster.Client, scope DeploymentScope, name string) (observedDeployment, map[string]string, error) {
	var live observedDeployment
	allowed := make(map[string]string, len(scope.Targets))
	seen := make(map[string]bool, len(scope.Targets))
	path := "/apis/apps/v1/namespaces/" + url.PathEscape(scope.Namespace) + "/deployments"
	err := walkObjects[observedDeployment](ctx, cli, path, "DeploymentList", "application/json",
		func(item *observedDeployment) string { return item.Metadata.UID },
		func(item *observedDeployment) error {
			m := item.Metadata
			if m.Namespace != scope.Namespace || m.Name == "" || seen[m.Name] ||
				(item.Kind != "" && item.Kind != "Deployment") || (item.APIVersion != "" && item.APIVersion != "apps/v1") {
				return errObservation
			}
			if scope.Targets[m.Name] == "" {
				return nil
			}
			seen[m.Name] = true
			allowed[m.UID] = m.Name
			if m.Name != name {
				return nil
			}
			// Kubernetes typed lists may omit the per-item TypeMeta.
			item.Kind, item.APIVersion = "Deployment", "apps/v1"
			redactContainers(item, scope.Targets[name])
			if !usableTreeRoot(item, scope.Targets[name]) {
				return errObservation
			}
			live = *item
			return nil
		})
	if err != nil || live.Metadata.UID == "" {
		return observedDeployment{}, nil, errObservation
	}
	return live, allowed, nil
}
