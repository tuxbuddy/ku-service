package service

import (
	"fmt"
	"testing"
	"time"

	"github.com/oekit/gormx/sqlitedrv"

	"github.com/tuxbuddy/kubuddy-service/pkg/db"
)

// TestExportSnapshotKeySecretsWithoutDeletedColumn 钉住 #165：
// kb_u_key_secret 没有 deleted 列（物理删除），导出不得再按 deleted=0 过滤；
// 真实 MySQL 上该条件会报 Error 1054 导致默认配置快照导出 500。
func TestExportSnapshotKeySecretsWithoutDeletedColumn(t *testing.T) {
	dsn := fmt.Sprintf("file:keysecret_%d?mode=memory&cache=shared", time.Now().UnixNano())
	d, err := sqlitedrv.Open(dsn)
	if err != nil {
		t.Fatalf("打开内存库失败: %v", err)
	}
	if err := d.AutoMigrate(&db.TableUserKeySecret{}); err != nil {
		t.Fatalf("建表失败: %v", err)
	}
	// 确认测试表确实没有 deleted 列（与生产 DDL 一致）。
	if d.Migrator().HasColumn(&db.TableUserKeySecret{}, "deleted") {
		t.Fatal("测试表不应存在 deleted 列")
	}
	desc := "demo key"
	row := db.TableUserKeySecret{
		ID: "ks-1", KBUserID: "u-1", UserSource: "dao",
		Secret: "ak-sk-demo", Description: &desc, Status: "enabled",
	}
	if err := d.Create(&row).Error; err != nil {
		t.Fatalf("插入 key secret 失败: %v", err)
	}
	s := &Services{DB: d}
	spec := &snapshotSpecOut{}
	if err := s.exportSnapshotKeySecrets(spec, nil); err != nil {
		t.Fatalf("导出 keySecrets 失败: %v", err)
	}
	if len(spec.KeySecrets) != 1 {
		t.Fatalf("导出条数 = %d, 期望 1", len(spec.KeySecrets))
	}
	got := spec.KeySecrets[0]
	if got.ID != "ks-1" || got.Secret != "ak-sk-demo" || got.Source == nil || *got.Source != "dao" {
		t.Fatalf("导出内容不符: %+v", got)
	}
}
