package service

// #168 回归：多副本下权限缓存的跨实例失效。
//
// 缺陷背景：权限写路径只调用 auth.EvictAuthority(s) 驱逐本实例 authorityCache；
// 其它副本继续按旧规则判定（最长 30 分钟 TTL）。本文件钉住数据库指纹监听 worker
// 对以下远端变更的失效：
//   - 授权（新增 user_group / group_role 绑定）⇒ 其它副本很快放行；
//   - 撤权（删除绑定）⇒ 其它副本很快收回；
//   - 禁用用户（kb_u_user.status）⇒ 其它副本下次请求不再放行；
//   - 登录写 last_login_* / update_time 不触发失效（保持既有登录踢出语义）。

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/oekit/gormx/sqlitedrv"

	"github.com/tuxbuddy/kubuddy-service/pkg/auth"
	"github.com/tuxbuddy/kubuddy-service/pkg/authz"
	"github.com/tuxbuddy/kubuddy-service/pkg/db"
)

// newAuthorityWatchServices 起一套带 RBAC 表的内存库服务集合。
func newAuthorityWatchServices(t *testing.T) *Services {
	t.Helper()
	dsn := fmt.Sprintf("file:authwatch_%d?mode=memory&cache=shared", time.Now().UnixNano())
	d, err := sqlitedrv.Open(dsn)
	if err != nil {
		t.Fatalf("打开内存库失败: %v", err)
	}
	if err := d.AutoMigrate(&db.TableUser{}, &db.TableGroup{}, &db.TableRole{},
		&db.TableGroupRole{}, &db.TableUserGroup{}); err != nil {
		t.Fatalf("建表失败: %v", err)
	}
	return &Services{DB: d}
}

// seedAuthorityWatchFixtures 造零权限用户 + 已启用用户组 + 含 cluster list 权限的角色。
func seedAuthorityWatchFixtures(t *testing.T, s *Services) {
	t.Helper()
	username := "rbactest"
	if err := s.DB.Create(&db.TableUser{
		ID: "u1", Username: &username, Source: auth.SourceDAO, Status: "enabled",
	}).Error; err != nil {
		t.Fatalf("插入用户失败: %v", err)
	}
	if err := s.DB.Create(&db.TableGroup{
		ID: "g1", Name: "viewer-group", Description: "d", Status: "enabled",
	}).Error; err != nil {
		t.Fatalf("插入用户组失败: %v", err)
	}
	if err := s.DB.Create(&db.TableRole{
		ID: "r1", Name: "viewer-kubuddy", Description: "d", ScopeType: "kubuddy",
		Rules: `{"rules":[{"apiGroup":"cluster.kubuddy.cn","resource":"cluster","verbs":["list"]}]}`,
	}).Error; err != nil {
		t.Fatalf("插入角色失败: %v", err)
	}
}

// authorityAllowsClusterList 判断装配结果里是否含 kubuddy 作用域的 list 权限。
func authorityAllowsClusterList(a *authz.Authority) bool {
	if a == nil {
		return false
	}
	for _, verbs := range a.Kubuddy {
		if verbs["list"] {
			return true
		}
	}
	return false
}

// TestAuthorityWatchInvalidatesRemoteGrantAndRevoke 钉住授权/撤权在其它副本的失效。
func TestAuthorityWatchInvalidatesRemoteGrantAndRevoke(t *testing.T) {
	t.Cleanup(auth.EvictAllAuthority)
	s := newAuthorityWatchServices(t)
	seedAuthorityWatchFixtures(t, s)
	auth.EvictAllAuthority()

	// 预热：零权限用户装配一次，缓存写入「无权限」。
	a, err := auth.GetAuthority(s.DB, auth.SourceDAO, "u1")
	if err != nil {
		t.Fatalf("预热装配权限失败: %v", err)
	}
	if authorityAllowsClusterList(a) {
		t.Fatalf("预热时不应有权限: %+v", a.Kubuddy)
	}

	old := authorityWatchInterval
	authorityWatchInterval = 15 * time.Millisecond
	t.Cleanup(func() { authorityWatchInterval = old })
	s.StartAuthorityWatchWorker()
	t.Cleanup(func() { _ = s.StopWorkers(context.Background()) })
	// 等 worker 拿到初始指纹，避免把初始读取当成「变化」。
	time.Sleep(50 * time.Millisecond)

	// 模拟另一副本直接写库授权（不调用本进程 EvictAuthority）。
	expiry := time.Date(2099, 12, 31, 0, 0, 0, 0, time.UTC)
	if err := s.DB.Create(&db.TableUserGroup{
		ID: "ug1", KBUserID: "u1", KBUserSource: auth.SourceDAO, KBGroupID: "g1",
		Status: "enabled", ExpiryDate: &expiry,
	}).Error; err != nil {
		t.Fatalf("模拟远端授权（user_group）失败: %v", err)
	}
	if err := s.DB.Create(&db.TableGroupRole{
		ID: "gr1", KBGroupID: "g1", KBRoleID: "r1",
	}).Error; err != nil {
		t.Fatalf("模拟远端授权（group_role）失败: %v", err)
	}
	deadline := time.Now().Add(3 * time.Second)
	granted := false
	for time.Now().Before(deadline) {
		a, err := auth.GetAuthority(s.DB, auth.SourceDAO, "u1")
		if err == nil && authorityAllowsClusterList(a) {
			granted = true
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if !granted {
		t.Fatal("其它副本授权后，本实例权限缓存未在期限内失效（仍按旧规则判定）")
	}

	// 模拟另一副本撤权：物理删除成员绑定（与 deleteUserGroupByUid 一致）。
	if err := s.DB.Unscoped().Where("id = ?", "ug1").Delete(&db.TableUserGroup{}).Error; err != nil {
		t.Fatalf("模拟远端撤权失败: %v", err)
	}
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		a, err := auth.GetAuthority(s.DB, auth.SourceDAO, "u1")
		if err == nil && !authorityAllowsClusterList(a) {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatal("其它副本撤权后，本实例权限缓存未在期限内失效（仍按旧规则判定）")
}

// TestAuthorityWatchInvalidatesRemoteUserDisable 钉住禁用用户（kb_u_user.status）
// 的跨实例失效：其它副本不能继续凭旧缓存放行。
func TestAuthorityWatchInvalidatesRemoteUserDisable(t *testing.T) {
	t.Cleanup(auth.EvictAllAuthority)
	s := newAuthorityWatchServices(t)
	seedAuthorityWatchFixtures(t, s)
	auth.EvictAllAuthority()

	u := &auth.User{ID: "u1", Source: auth.SourceDAO}
	if err := auth.CheckAuthority(s.DB, u); err != nil {
		t.Fatalf("预热 CheckAuthority 应放行: %v", err)
	}

	old := authorityWatchInterval
	authorityWatchInterval = 15 * time.Millisecond
	t.Cleanup(func() { authorityWatchInterval = old })
	s.StartAuthorityWatchWorker()
	t.Cleanup(func() { _ = s.StopWorkers(context.Background()) })
	time.Sleep(50 * time.Millisecond)

	if err := s.DB.Model(&db.TableUser{}).Where("id = ?", "u1").
		Updates(map[string]any{"status": "disabled", "update_time": time.Now()}).Error; err != nil {
		t.Fatalf("模拟远端禁用用户失败: %v", err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if errors.Is(auth.CheckAuthority(s.DB, u), auth.ErrAccountExpired) {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatal("其它副本禁用用户后，本实例仍按旧缓存放行（未失效）")
}

// TestAuthorityFingerprintCoversAuthColumnsButIgnoresLogin 钉住指纹的列选择：
// 影响授权判定的列（status / role_rules …）必须纳入，登录字段不得纳入。
func TestAuthorityFingerprintCoversAuthColumnsButIgnoresLogin(t *testing.T) {
	s := newAuthorityWatchServices(t)
	seedAuthorityWatchFixtures(t, s)

	fp0, err := s.authorityFingerprint()
	if err != nil {
		t.Fatalf("计算初始指纹失败: %v", err)
	}
	now := time.Now()
	// 登录只写 last_login_* / password_try_* / update_time：不应改变指纹。
	if err := s.DB.Model(&db.TableUser{}).Where("id = ?", "u1").Updates(map[string]any{
		"last_login_token_id": "tok-1",
		"last_login_time":     now,
		"last_login_ip":       "10.0.0.1",
		"update_time":         now,
	}).Error; err != nil {
		t.Fatalf("模拟登录更新失败: %v", err)
	}
	fp1, err := s.authorityFingerprint()
	if err != nil {
		t.Fatalf("计算登录后指纹失败: %v", err)
	}
	if fp1 != fp0 {
		t.Fatal("登录字段变化不应触发权限缓存失效")
	}

	// 用户禁用（status 变化）是授权判定依据 ⇒ 指纹必须变化。
	if err := s.DB.Model(&db.TableUser{}).Where("id = ?", "u1").
		Updates(map[string]any{"status": "disabled", "update_time": now}).Error; err != nil {
		t.Fatalf("模拟用户禁用失败: %v", err)
	}
	fp2, err := s.authorityFingerprint()
	if err != nil {
		t.Fatalf("计算禁用后指纹失败: %v", err)
	}
	if fp2 == fp0 {
		t.Fatal("用户禁用应改变权限指纹")
	}

	// 角色规则变更同样必须被指纹覆盖。
	if err := s.DB.Model(&db.TableRole{}).Where("id = ?", "r1").
		Updates(map[string]any{"role_rules": `{"rules":[{"apiGroup":"cluster.kubuddy.cn","resource":"cluster","verbs":["get"]}]}`}).Error; err != nil {
		t.Fatalf("模拟角色规则变更失败: %v", err)
	}
	fp3, err := s.authorityFingerprint()
	if err != nil {
		t.Fatalf("计算角色变更后指纹失败: %v", err)
	}
	if fp3 == fp2 {
		t.Fatal("角色规则变更应改变权限指纹")
	}
}
