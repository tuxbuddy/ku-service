package service

// 权限缓存（pkg/auth 的 authorityCache）的跨实例失效监听（#168）。
//
// 背景：RBAC 写路径（用户 / 用户组 / 角色 / 组-角色 / 用户-组）写完后只调用
// auth.EvictAuthority / auth.EvictAuthorities 驱逐**本实例**的权限缓存；多副本下
// 其它副本仍按旧规则判定，直到 authorityCache 的 30 分钟 TTL 过期（授权后部分
// 副本仍 403，撤权后部分副本仍 200）。
//
// 本 worker 每个副本都运行（不受 leader 门控）：周期性计算 kb_u_user / kb_u_group /
// kb_u_role / kb_u_group_role / kb_u_user_group 中「影响授权判定」的列指纹，发现
// 变化即清空本实例权限缓存与菜单缓存，下一次请求重新从库里装配。
//
// ⚠ 指纹只取影响判定的列：
//   - kb_u_user 取 status / user_expiry_date / deleted，**不取** last_login_token_id /
//     last_login_time / update_time —— 登录会改写这些列，但上游登录不驱逐权限缓存
//     （缓存盾语义：旧会话在新登录后不会立刻被踢），把它们纳进指纹会让每次登录
//     清空全站 authorityCache，改变既有登录踢出语义。
//   - 删除是物理 DELETE（见 auth.go deleteGroupByUid 说明），指纹包含全部行
//     （Unscoped）⇒ 行消失同样触发变化。
//   - 用户组过期由 expiry_date 时间自然到达决定，不在本指纹范围内（与原缓存
//     TTL 语义一致；本修复只解决写路径跨实例失效）。

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/oekit/logx"

	"github.com/tuxbuddy/kubuddy-service/pkg/auth"
	"github.com/tuxbuddy/kubuddy-service/pkg/db"
)

// authorityWatchInterval 是权限相关表跨实例变更的轮询周期（测试可调小）。
var authorityWatchInterval = 500 * time.Millisecond

// StartAuthorityWatchWorker 启动权限缓存跨实例失效监听 worker。
func (s *Services) StartAuthorityWatchWorker() {
	if s == nil || s.DB == nil {
		return
	}
	s.goWorker(func(ctx context.Context) {
		watchFingerprint(ctx, authorityWatchInterval, s.authorityFingerprint, func() {
			s.invalidateAuthorityCaches()
			logx.Debug("检测到权限配置跨实例变更，已失效本实例权限缓存")
		})
	})
}

// invalidateAuthorityCaches 失效本实例依赖 RBAC 的缓存（权限规则 + 菜单树）。
func (s *Services) invalidateAuthorityCaches() {
	auth.EvictAllAuthority()
	evictKubuddyMenuCache()
}

// authorityFingerprint 计算 RBAC 相关表的指纹（仅影响授权判定的列，含已删除行）。
func (s *Services) authorityFingerprint() (string, error) {
	h := sha256.New()
	write := func(label string, parts []string) {
		sort.Strings(parts)
		h.Write([]byte(label))
		h.Write([]byte{0})
		for _, p := range parts {
			h.Write([]byte(p))
			h.Write([]byte{'\n'})
		}
	}
	del := func(row db.SoftDelete) string { return strconv.Itoa(int(row)) }

	var users []db.TableUser
	if err := s.DB.Unscoped().Model(&db.TableUser{}).
		Select("id, status, user_expiry_date, deleted").
		Find(&users).Error; err != nil {
		return "", err
	}
	parts := make([]string, 0, len(users))
	for _, row := range users {
		parts = append(parts, strings.Join([]string{
			row.ID, row.Status, authorityFingerprintTime(row.UserExpiryDate), del(row.Deleted),
		}, "|"))
	}
	write("users", parts)

	var groups []db.TableGroup
	if err := s.DB.Unscoped().Model(&db.TableGroup{}).
		Select("id, status, deleted").
		Find(&groups).Error; err != nil {
		return "", err
	}
	parts = parts[:0]
	for _, row := range groups {
		parts = append(parts, row.ID+"|"+row.Status+"|"+del(row.Deleted))
	}
	write("groups", parts)

	var roles []db.TableRole
	if err := s.DB.Unscoped().Model(&db.TableRole{}).
		Select("id, scope_type, role_rules, deleted").
		Find(&roles).Error; err != nil {
		return "", err
	}
	parts = parts[:0]
	for _, row := range roles {
		parts = append(parts, strings.Join([]string{
			row.ID, row.ScopeType, row.Rules, del(row.Deleted),
		}, "|"))
	}
	write("roles", parts)

	var groupRoles []db.TableGroupRole
	if err := s.DB.Unscoped().Model(&db.TableGroupRole{}).
		Select("id, kb_group_id, kb_role_id, scope_cluster, scope_namespace, deleted").
		Find(&groupRoles).Error; err != nil {
		return "", err
	}
	parts = parts[:0]
	for _, row := range groupRoles {
		parts = append(parts, strings.Join([]string{
			row.ID, row.KBGroupID, row.KBRoleID, row.ScopeCluster, row.ScopeNamespace, del(row.Deleted),
		}, "|"))
	}
	write("group_roles", parts)

	var userGroups []db.TableUserGroup
	if err := s.DB.Unscoped().Model(&db.TableUserGroup{}).
		Select("id, kb_user_id, kb_user_source, kb_group_id, status, expiry_date, deleted").
		Find(&userGroups).Error; err != nil {
		return "", err
	}
	parts = parts[:0]
	for _, row := range userGroups {
		parts = append(parts, strings.Join([]string{
			row.ID, row.KBUserID, row.KBUserSource, row.KBGroupID, row.Status,
			authorityFingerprintTime(row.ExpiryDate), del(row.Deleted),
		}, "|"))
	}
	write("user_groups", parts)

	return hex.EncodeToString(h.Sum(nil)), nil
}

// authorityFingerprintTime 把可空时间格式化为稳定字符串（nil ⇒ 空串）。
func authorityFingerprintTime(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}
