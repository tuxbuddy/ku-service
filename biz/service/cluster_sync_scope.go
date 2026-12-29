package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"

	"gorm.io/gorm"

	"github.com/tuxbuddy/kubuddy-service/pkg/db"
)

// Keys match cachedResourceSyncTypes. An explicitly empty scope means live
// access only. An absent key keeps the original discovery and retry policy.
// Scopes are immutable after startup and never replace Kubernetes RBAC.
type clusterSyncScope map[string]string

const liveImportStatus = "live"

func parseClusterSyncScopes(raw string) (map[string]clusterSyncScope, error) {
	if raw == "" {
		return nil, nil
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, errors.New("expected a JSON object keyed by cluster UID")
	}
	result := make(map[string]clusterSyncScope)
	for dec.More() {
		key, err := dec.Token()
		id, ok := key.(string)
		if err != nil || !ok || id == "" || id != strings.TrimSpace(id) {
			return nil, errors.New("invalid cluster UID")
		}
		if _, exists := result[id]; exists {
			return nil, fmt.Errorf("duplicate cluster UID %q", id)
		}
		var value any
		if err := dec.Decode(&value); err != nil {
			return nil, fmt.Errorf("invalid scope for cluster %q", id)
		}
		scope := make(clusterSyncScope)
		result[id] = scope
		if value == liveImportStatus {
			continue
		}
		resources, ok := value.([]any)
		if !ok || len(resources) == 0 {
			return nil, fmt.Errorf("cluster %q needs a nonempty resource array or \"live\"", id)
		}
		for _, entry := range resources {
			resource, ok := entry.(string)
			if !ok || strings.HasPrefix(resource, "/") {
				return nil, fmt.Errorf("expected group/resource for cluster %q (use core for the core API)", id)
			}
			k := resource
			if strings.HasPrefix(resource, "core/") {
				k = strings.TrimPrefix(resource, "core")
			}
			mode, supported := cachedResourceSyncTypes[k]
			if !supported {
				return nil, fmt.Errorf("unsupported cache resource %q for cluster %q", resource, id)
			}
			if _, exists := scope[k]; exists {
				return nil, fmt.Errorf("duplicate resource %q for cluster %q", resource, id)
			}
			scope[k] = mode
		}
	}
	if t, err := dec.Token(); err != nil || t != json.Delim('}') {
		return nil, errors.New("incomplete cluster scopes")
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("unexpected data after cluster scopes")
	}
	return result, nil
}

func (scope clusterSyncScope) resources() []string {
	out := make([]string, 0, len(scope))
	for key := range scope {
		if strings.HasPrefix(key, "/") {
			key = "core" + key
		}
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

func (s *Services) liveOnly(id string) bool {
	scope, ok := s.syncScopes[id]
	return ok && len(scope) == 0
}

func (s *Services) syncAllowed(id, group, resource string) bool {
	scope, ok := s.syncScopes[id]
	if !ok {
		return true
	}
	_, allowed := scope[group+"/"+resource]
	return allowed
}

// ConfigureClusterSyncScopes is called once, before the worker/HTTP goroutines.
// All replicas must share the same scopes. Stop old workers before changing them.
// Refuse to strand cached objects. Never delete object history or audit logs.
func (s *Services) ConfigureClusterSyncScopes(raw string) error {
	scopes, err := parseClusterSyncScopes(raw)
	if err != nil {
		return err
	}
	err = s.DB.Transaction(func(tx *gorm.DB) error {
		// Live-only connections rejoin discovery when the setting is removed.
		var live []string
		if err := tx.Model(&db.TableCluster{}).Where("import_status = ? AND deleted = ?", liveImportStatus, 0).Pluck("id", &live).Error; err != nil {
			return err
		}
		for _, id := range live {
			if _, configured := scopes[id]; !configured {
				if err := tx.Model(&db.TableCluster{}).Where("id = ? AND import_status = ?", id, liveImportStatus).Update("import_status", "importing").Error; err != nil {
					return err
				}
			}
		}
		ids := make([]string, 0, len(scopes))
		for id := range scopes {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			if err := scopes[id].reconcile(tx, id); err != nil {
				return fmt.Errorf("cluster %q: %w", id, err)
			}
		}
		return nil
	})
	if err == nil {
		s.syncScopes = scopes
	}
	return err
}

func (scope clusterSyncScope) reconcile(tx *gorm.DB, id string) error {
	var row db.TableCluster
	if err := tx.Select("id", "import_status").Where("id = ? AND deleted = ?", id, 0).First(&row).Error; err != nil {
		return err
	}
	if row.ID != id {
		return errors.New("cluster UID must match exactly")
	}
	var cached []db.TableClusterSyncData
	if err := tx.Distinct("k8s_api_group", "k8s_resource_name").Where("cluster_id = ?", id).Find(&cached).Error; err != nil {
		return err
	}
	for _, item := range cached {
		key := item.K8sAPIGroup + "/" + item.K8sResourceName
		if _, allowed := scope[key]; !allowed {
			return fmt.Errorf("existing cache for %s is outside sync scope, use a separate connection or handle its data first", key)
		}
	}
	var tasks []db.TableClusterSyncTask
	if err := tx.Where("cluster_id = ?", id).Find(&tasks).Error; err != nil {
		return err
	}
	var obsolete []string
	ready := make(map[string]bool)
	for _, task := range tasks {
		if len(scope) > 0 && task.K8sAPIVersion == mcpSyncTaskManagerVersion {
			continue
		}
		key := task.K8sAPIGroup + "/" + task.K8sResourceName
		if _, keep := scope[key]; !keep {
			obsolete = append(obsolete, task.ID)
		} else if task.FullSyncStatus == "success" {
			ready[key] = true
		}
	}
	if len(obsolete) > 0 {
		if err := tx.Where("cluster_id = ? AND id IN ?", id, obsolete).Delete(&db.TableClusterSyncTask{}).Error; err != nil {
			return err
		}
	}
	status := derefStr(row.ImportStatus)
	switch {
	case len(scope) == 0:
		status = liveImportStatus
	case status == liveImportStatus || (status == "success" && len(ready) < len(scope)):
		status = "importing"
	}
	if status != derefStr(row.ImportStatus) {
		return tx.Model(&db.TableCluster{}).Where("id = ?", id).Update("import_status", status).Error
	}
	return nil
}

// Resolve against the database collation before consulting the UID map.
func (s *Services) syncClusterID(uid string) (string, error) {
	var row db.TableCluster
	err := s.DB.Select("id").Where("id = ?", uid).Limit(1).Find(&row).Error
	return row.ID, err
}
