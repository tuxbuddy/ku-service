package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"
	"time"

	"github.com/oekit/logx"

	"github.com/tuxbuddy/kubuddy-service/pkg/db"
)

// systemConfigWatchInterval 是跨实例系统配置变更的轮询周期（测试可调小）。
var systemConfigWatchInterval = 2 * time.Second

// StartSystemConfigWatchWorker 启动系统配置跨实例失效监听 worker。
//
// 背景（#166）：系统配置读缓存（sysconf.Store 的原文缓存 / 对象缓存）是进程内的，
// 写方只调用本实例的 Invalidate；多副本下 A 更新配置后 B/C 仍命中旧缓存，
// 直到各自的 TTL（ConfigCache.systemConfig 默认 5 分钟）过期。
//
// 本 worker 周期性读取 kb_system_config 的「id + update_time」指纹（含历史行，
// 覆盖插入/更新/裁剪），发现与上次不同即失效本实例的全部系统配置缓存、菜单缓存、
// OIDC 密钥缓存并重载 JWT 密钥（与 updateSystemConfigById 的本地失效集合对齐）。
// 每个副本都运行（不受 leader 门控）：失效只作用于本进程。
func (s *Services) StartSystemConfigWatchWorker() {
	if s == nil || s.DB == nil || s.Conf == nil {
		return
	}
	s.goWorker(func(ctx context.Context) {
		last, err := s.systemConfigFingerprint()
		had := err == nil
		ticker := time.NewTicker(systemConfigWatchInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
			fp, err := s.systemConfigFingerprint()
			if err != nil {
				// 数据库暂不可用：保持上次指纹，下一拍重试。
				continue
			}
			if had && fp != last {
				s.invalidateSystemConfigCaches()
				logx.Debug("检测到系统配置跨实例变更，已失效本实例缓存")
			}
			last, had = fp, true
		}
	})
}

// systemConfigFingerprint 计算 kb_system_config 全表的指纹（id + update_time）。
// 用全表而不是仅 is_current 行：写方会同时写当前行与历史行，任一行增删改
// 都应触发其它实例失效。
func (s *Services) systemConfigFingerprint() (string, error) {
	var rows []db.TableSystemConfig
	if err := s.DB.Select("id", "update_time").Find(&rows).Error; err != nil {
		return "", err
	}
	parts := make([]string, 0, len(rows))
	for _, row := range rows {
		parts = append(parts, row.ID+"|"+row.UpdateTime.UTC().Format(time.RFC3339Nano))
	}
	sort.Strings(parts)
	sum := sha256.Sum256([]byte(strings.Join(parts, "\n")))
	return hex.EncodeToString(sum[:]), nil
}

// invalidateSystemConfigCaches 失效本实例全部依赖系统配置的缓存。
func (s *Services) invalidateSystemConfigCaches() {
	if s.Conf != nil {
		s.Conf.InvalidateAll()
	}
	evictKubuddyMenuCache()
	if s.Keys != nil {
		s.Keys.Reload()
	}
}
