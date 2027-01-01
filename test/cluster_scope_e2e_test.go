package test

import (
	"fmt"
	"testing"
	"time"

	"github.com/tuxbuddy/kubuddy-service/biz/service"
	"github.com/tuxbuddy/kubuddy-service/pkg/config"
	"github.com/tuxbuddy/kubuddy-service/pkg/db"
)

// Exercise the real schema, including the database collation, soft-delete
// predicates, empty core group and manager/task cleanup. All writes roll back.
func TestClusterScopeStartup(t *testing.T) {
	for _, tc := range []struct {
		name string
		cfg  *config.Config
	}{
		{"mysql", mysqlTestConfig()}, {"postgres", postgresTestConfig()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, err := db.New(tc.cfg)
			if err != nil {
				t.Fatal(err)
			}
			tx := d.Begin()
			if tx.Error != nil {
				t.Fatal(tx.Error)
			}
			defer tx.Rollback()
			svc := &service.Services{DB: tx, Cfg: tc.cfg}
			key := fmt.Sprintf("scope%v", time.Now().UnixNano())
			for _, id := range []string{key, key + "b"} {
				input := db.TableCluster{ID: id, Name: id, ImportType: "token", ImportSecretInfo: "test", APIServerURL: "https://unused.invalid", ImportStatus: new("failed"), CacheHealthStatus: new("ready")}
				if err := tx.Create(&input).Error; err != nil {
					t.Fatal(err)
				}
				for _, r := range []string{"configmaps", "nodes"} {
					task := db.TableClusterSyncTask{ID: id + "_" + r, ClusterID: id, K8sAPIGroup: "", K8sAPIVersion: "v1", K8sResourceName: r, K8sKind: "Test", FullSyncStatus: "failed"}
					if err := tx.Create(&task).Error; err != nil {
						t.Fatal(err)
					}
				}
			}
			raw := config.ClusterSyncScopes{key: {Resources: []string{"core/nodes"}}, key + "b": {Live: true}}
			for range 2 {
				if err := svc.ConfigureClusterSyncScopes(raw); err != nil {
					t.Fatal(err)
				}
			}
			var tasks []db.TableClusterSyncTask
			if err := tx.Where("cluster_id IN ?", []string{key, key + "b"}).Find(&tasks).Error; err != nil || len(tasks) != 1 || tasks[0].ClusterID != key || tasks[0].K8sResourceName != "nodes" || tasks[0].FullSyncStatus != "failed" {
				t.Fatalf("unexpected tasks after scoped restart: %+v, %v", tasks, err)
			}
			check := func(want string) {
				t.Helper()
				var cluster db.TableCluster
				if err := tx.Where("id = ?", key+"b").First(&cluster).Error; err != nil {
					t.Fatal(err)
				}
				if cluster.ImportStatus == nil || *cluster.ImportStatus != want || cluster.CacheHealthStatus == nil || *cluster.CacheHealthStatus != "ready" {
					t.Fatalf("expected import status %q and unchanged health", want)
				}
			}
			check("live")
			if err := svc.ConfigureClusterSyncScopes(nil); err != nil {
				t.Fatal(err)
			}
			check("importing")
		})
	}
}
