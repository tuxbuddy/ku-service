package service

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/oekit/gormx/sqlitedrv"

	"github.com/tuxbuddy/kubuddy-service/pkg/db"
	"github.com/tuxbuddy/kubuddy-service/pkg/sysconf"
)

// TestSystemConfigWatchInvalidatesRemoteChange 钉住 #166：
// 多副本下其它实例写库不会触发本进程 Invalidate；监听 worker 必须检测到
// kb_system_config 变更并失效本实例的系统配置缓存（无需等 5 分钟 TTL）。
func TestSystemConfigWatchInvalidatesRemoteChange(t *testing.T) {
	dsn := fmt.Sprintf("file:syswatch_%d?mode=memory&cache=shared", time.Now().UnixNano())
	d, err := sqlitedrv.Open(dsn)
	if err != nil {
		t.Fatalf("打开内存库失败: %v", err)
	}
	if err := d.AutoMigrate(&db.TableSystemConfig{}); err != nil {
		t.Fatalf("建表失败: %v", err)
	}
	now := time.Now()
	row := db.TableSystemConfig{
		ID: "00000000700", Name: "ConfigBranding", Value: `{"title":"OldTitle"}`,
		IsCurrent: true, TargetType: "cn.kubuddy.systemconfig.config.ConfigBranding",
		TargetService: "kubuddy-server", CreateTime: now, UpdateTime: now,
	}
	if err := d.Create(&row).Error; err != nil {
		t.Fatalf("插入配置失败: %v", err)
	}
	store := sysconf.New(d)
	s := &Services{DB: d, Conf: store}
	if got := store.LoadBranding().Title; got != "OldTitle" {
		t.Fatalf("预热后 title = %q, 期望 OldTitle", got)
	}

	oldInterval := systemConfigWatchInterval
	systemConfigWatchInterval = 20 * time.Millisecond
	defer func() { systemConfigWatchInterval = oldInterval }()
	s.StartSystemConfigWatchWorker()
	defer func() { _ = s.StopWorkers(context.Background()) }()
	// 等待 worker 读取初始指纹，再模拟「另一实例直接写库」（不调用本地 Invalidate）。
	time.Sleep(60 * time.Millisecond)
	if err := d.Model(&db.TableSystemConfig{}).
		Where("id = ?", row.ID).
		Updates(map[string]any{"value": `{"title":"NewTitle"}`, "update_time": now.Add(time.Second)}).Error; err != nil {
		t.Fatalf("模拟远端更新失败: %v", err)
	}
	if got := store.LoadBranding().Title; got != "OldTitle" {
		t.Fatalf("更新后、监听失效前缓存应仍为旧值 OldTitle，实际 %q", got)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if store.LoadBranding().Title == "NewTitle" {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("监听 worker 未在期限内失效本地缓存：title = %q", store.LoadBranding().Title)
}
