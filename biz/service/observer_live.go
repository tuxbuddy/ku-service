package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/tuxbuddy/kubuddy-service/pkg/cluster"
)

// maxObservedLiveBytes bounds a direct apiserver read. Kubernetes limits a
// ConfigMap to 1 MiB; the extra room covers JSON escaping and the envelope.
const maxObservedLiveBytes = 4 << 20

// observerImagePullSecret is only the referenced Secret name.
type observerImagePullSecret struct {
	Name string `json:"name"`
}

type observerLiveMetadata struct {
	Name              string     `json:"name"`
	Namespace         string     `json:"namespace"`
	UID               string     `json:"uid"`
	ResourceVersion   string     `json:"resourceVersion"`
	Generation        int64      `json:"generation,omitempty"`
	DeletionTimestamp *time.Time `json:"deletionTimestamp,omitempty"`
}

// observedLiveDeployment is the redacted direct apiserver view of one target
// Deployment. Only the configured container is kept; secret contents and pod
// environment never cross this boundary.
type observedLiveDeployment struct {
	Kind       string               `json:"kind"`
	APIVersion string               `json:"apiVersion"`
	Metadata   observerLiveMetadata `json:"metadata"`
	Spec       struct {
		Replicas *int32 `json:"replicas"`
		Paused   bool   `json:"paused"`
		Template struct {
			Spec struct {
				Containers       []observerContainer       `json:"containers"`
				ImagePullSecrets []observerImagePullSecret `json:"imagePullSecrets,omitempty"`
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
	} `json:"status"`
}

// LiveDeploymentObservation is a direct, non-cached read of one authorized
// Deployment. Callers compare UID, resourceVersion and generation themselves.
type LiveDeploymentObservation struct {
	Schema      int                    `json:"schema"`
	ClusterID   string                 `json:"clusterId"`
	ClusterName string                 `json:"clusterName"`
	ObservedAt  int64                  `json:"observedAt"`
	Deployment  observedLiveDeployment `json:"deployment"`
}

// observedConfigMap is the direct apiserver view of one whitelisted ConfigMap.
// Data is returned unchanged; the caller is responsible for showing only
// expected keys.
type observedConfigMap struct {
	Kind       string               `json:"kind"`
	APIVersion string               `json:"apiVersion"`
	Metadata   observerLiveMetadata `json:"metadata"`
	Data       map[string]string    `json:"data"`
}

// ConfigMapObservation is a direct, non-cached read of one whitelisted
// ConfigMap in the credential's fixed namespace.
type ConfigMapObservation struct {
	Schema      int               `json:"schema"`
	ClusterID   string            `json:"clusterId"`
	ClusterName string            `json:"clusterName"`
	ObservedAt  int64             `json:"observedAt"`
	ConfigMap   observedConfigMap `json:"configMap"`
}

// ObserveLiveDeployment reads one allowed Deployment directly from the
// apiserver. It never falls back to the sync cache.
func (s *Services) ObserveLiveDeployment(ctx context.Context, scope DeploymentScope, name string) (*LiveDeploymentObservation, error) {
	if !scope.Valid() || scope.Targets[name] == "" {
		return nil, errObservation
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	row, cli, err := s.observedClient(ctx, scope)
	if err != nil {
		return nil, err
	}
	found, err := readObservedLiveDeployment(ctx, cli, scope.Namespace, name)
	if err != nil {
		return nil, err
	}
	item := *found
	m := item.Metadata
	if (item.Kind != "" && item.Kind != "Deployment") || (item.APIVersion != "" && item.APIVersion != "apps/v1") ||
		m.Name != name || m.Namespace != scope.Namespace || m.UID == "" || m.ResourceVersion == "" || m.Generation <= 0 ||
		item.Spec.Replicas == nil || *item.Spec.Replicas < 0 {
		return nil, errObservation
	}
	item.Kind, item.APIVersion = "Deployment", "apps/v1"
	container := scope.Targets[name]
	filtered := make([]observerContainer, 0, 1)
	for _, c := range item.Spec.Template.Spec.Containers {
		if c.Name == container {
			filtered = append(filtered, c)
		}
	}
	if len(filtered) != 1 || filtered[0].Image == "" {
		return nil, errObservation
	}
	item.Spec.Template.Spec.Containers = filtered
	secrets := make([]observerImagePullSecret, 0, len(item.Spec.Template.Spec.ImagePullSecrets))
	for _, secret := range item.Spec.Template.Spec.ImagePullSecrets {
		if secret.Name == "" {
			return nil, errObservation
		}
		secrets = append(secrets, secret)
	}
	if len(secrets) == 0 {
		item.Spec.Template.Spec.ImagePullSecrets = nil
	} else {
		item.Spec.Template.Spec.ImagePullSecrets = secrets
	}
	return &LiveDeploymentObservation{Schema: 1, ClusterID: row.ID, ClusterName: row.Name, ObservedAt: time.Now().Unix(), Deployment: item}, nil
}

// readObservedLiveDeployment reads one Deployment directly from the apiserver
// with a fieldSelector-limited list. A list is used instead of a single-object
// GET so an imported cluster identity that only has list permission (the same
// verb the observer cache sync needs) can perform the live check. Only the
// scope-pinned name is accepted; any other listed item is ignored.
func readObservedLiveDeployment(ctx context.Context, cli *cluster.Client, namespace, name string) (*observedLiveDeployment, error) {
	path := "/apis/apps/v1/namespaces/" + url.PathEscape(namespace) + "/deployments"
	selector := url.Values{"fieldSelector": {"metadata.name=" + name}}
	var found *observedLiveDeployment
	err := walkObjectsWith[observedLiveDeployment](ctx, cli, path, "DeploymentList", "application/json", selector,
		func(item *observedLiveDeployment) string { return item.Metadata.UID },
		func(item *observedLiveDeployment) error {
			if item.Metadata.Namespace != namespace {
				return errObservation
			}
			if item.Metadata.Name != name {
				return nil
			}
			if found != nil {
				return errObservation
			}
			copied := *item
			found = &copied
			return nil
		})
	if err != nil || found == nil {
		return nil, errObservation
	}
	return found, nil
}

// ObserveConfigMap reads one whitelisted ConfigMap directly from the
// apiserver. Names outside scope.ConfigMaps are rejected before any request.
func (s *Services) ObserveConfigMap(ctx context.Context, scope DeploymentScope, name string) (*ConfigMapObservation, error) {
	if !scope.AllowsConfigMap(name) {
		return nil, errObservation
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	row, cli, err := s.observedClient(ctx, scope)
	if err != nil {
		return nil, err
	}
	path := "/api/v1/namespaces/" + url.PathEscape(scope.Namespace) + "/configmaps/" + url.PathEscape(name)
	var item observedConfigMap
	if err := readObservedObject(ctx, cli, path, &item); err != nil {
		return nil, err
	}
	m := item.Metadata
	if (item.Kind != "" && item.Kind != "ConfigMap") || (item.APIVersion != "" && item.APIVersion != "v1") ||
		m.Name != name || m.Namespace != scope.Namespace || m.UID == "" || m.ResourceVersion == "" {
		return nil, errObservation
	}
	item.Kind, item.APIVersion = "ConfigMap", "v1"
	if item.Data == nil {
		item.Data = map[string]string{}
	}
	return &ConfigMapObservation{Schema: 1, ClusterID: row.ID, ClusterName: row.Name, ObservedAt: time.Now().Unix(), ConfigMap: item}, nil
}

// readObservedObject performs one bounded GET without following redirects.
func readObservedObject(ctx context.Context, cli *cluster.Client, path string, out any) error {
	client := *cli.HTTP
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cli.Host+path, nil)
	if err != nil {
		return errObservation
	}
	req.Header.Set("Accept", "application/json")
	if cli.BearerToken != "" {
		req.Header.Set("Authorization", "Bearer "+cli.BearerToken)
	}
	resp, err := client.Do(req)
	if err != nil {
		return errObservation
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errObservation
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxObservedLiveBytes+1))
	if err != nil || len(body) > maxObservedLiveBytes || json.Unmarshal(body, out) != nil {
		return errObservation
	}
	return nil
}
