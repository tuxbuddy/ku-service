package rpc

import (
	"strings"
	"testing"
	"time"

	"github.com/bytedance/gopkg/cloud/metainfo"
	"github.com/oekit/gormx/sqlitedrv"

	"github.com/yi-nology/kubuddy-service/biz/service"
	gen "github.com/yi-nology/kubuddy-service/kitex_gen/kubuddyrpc"
	"github.com/yi-nology/kubuddy-service/pkg/auth"
	"github.com/yi-nology/kubuddy-service/pkg/db"
	"github.com/yi-nology/kubuddy-service/rpcx"
)

// 普通机器凭据的 list/get 分开授权。只有获准读取详情的调用方才能区分集群不存在。
func TestMachineClusterReadPermissions(t *testing.T) {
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
	must(d.AutoMigrate(&db.TableUser{}, &db.TableUserKeySecret{}, &db.TableUserGroup{},
		&db.TableGroup{}, &db.TableGroupRole{}, &db.TableRole{}, &db.TableCluster{}, &db.TableClusterSyncData{}))

	const uid = "rpc-cluster-reader"
	evict := func() { auth.EvictAuthority(auth.SourceDAO, uid) }
	evict()
	t.Cleanup(evict)
	secret := strings.Repeat("a", 64)
	must(d.Create(&db.TableUser{ID: uid, Username: new("reader"), Status: "enabled"}).Error)
	must(d.Create(&db.TableUserKeySecret{ID: "machine", KBUserID: uid, UserSource: auth.SourceDAO, Secret: secret, Status: "active"}).Error)
	ctx := metainfo.WithPersistentValue(t.Context(), rpcx.AccessKeyMetaKey, "machine."+secret)
	s := New(&service.Services{DB: d})
	check := func(listCode, getCode int32) {
		t.Helper()
		_, listErr := s.ListClusters(ctx, &gen.ListClustersReq{})
		_, objectErr := s.ListK8sObjects(ctx, &gen.ListK8sObjectsReq{ApiGroup: new("apps"), Resource: new("deployments")})
		if listCode == 0 {
			must(listErr)
			must(objectErr)
		} else {
			assertBizCode(t, listErr, listCode)
			assertBizCode(t, objectErr, listCode)
		}
		_, getErr := s.GetCluster(ctx, &gen.GetClusterReq{Uid: "missing"})
		assertBizCode(t, getErr, getCode)
	}
	check(CodeForbidden, CodeForbidden)

	future := time.Now().Add(48 * time.Hour)
	must(d.Create(&db.TableGroup{ID: "g", Name: "readers", Status: "enabled"}).Error)
	must(d.Create(&db.TableUserGroup{ID: "ug", KBUserID: uid, KBUserSource: auth.SourceDAO, KBGroupID: "g", Status: "enabled", ExpiryDate: &future}).Error)
	must(d.Create(&db.TableRole{ID: "r", Name: "reader", ScopeType: "kuboard",
		Rules: `{"rules":[{"apiGroup":"cluster.kuboard.cn","resource":"cluster","verbs":["list"]}]}`}).Error)
	must(d.Create(&db.TableGroupRole{ID: "gr", KBGroupID: "g", KBRoleID: "r"}).Error)
	evict()
	check(0, CodeForbidden)

	must(d.Model(&db.TableRole{}).Where("id = ?", "r").Update("role_rules",
		`{"rules":[{"apiGroup":"cluster.kuboard.cn","resource":"cluster","verbs":["get"]}]}`).Error)
	evict()
	check(CodeForbidden, CodeNotFound)

	// 即使角色缓存已命中，账号状态的变化也要在下一次请求生效。
	user := db.TableUser{ID: uid}
	must(d.Model(&user).Update("status", "disabled").Error)
	check(CodeUnauthorized, CodeUnauthorized)
	must(d.Model(&user).Updates(map[string]any{"status": "enabled", "user_expiry_date": time.Now().Add(-48 * time.Hour)}).Error)
	check(CodeUnauthorized, CodeUnauthorized)
	must(d.Model(&user).Update("user_expiry_date", nil).Error)
	check(CodeForbidden, CodeNotFound)
	must(d.Delete(&user).Error)
	check(CodeUnauthorized, CodeUnauthorized)
}
