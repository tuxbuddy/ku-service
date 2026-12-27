package test

import (
	"context"
	"os"
	"slices"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/tuxbuddy/kubuddy-service/pkg/config"
	"github.com/tuxbuddy/kubuddy-service/pkg/db"
	"github.com/tuxbuddy/kubuddy-service/pkg/ddl"
)

// TestDDLApply 验证新装基线和重启行为，验证 Go 侧执行器与双轨方言。
func TestDDLApply(t *testing.T) {
	cases := []struct {
		name string
		cfg  *config.Config
	}{
		{"mysql", mysqlTestConfig()},
		{"postgres", postgresTestConfig()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := tc.cfg
			d, err := db.New(cfg)
			if err != nil {
				t.Fatalf("连接失败: %v", err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			if err := db.Ping(ctx, d); err != nil {
				t.Fatalf("探活失败: %v", err)
			}
			// 登录读取整行。只投影身份和密码会漏掉驱动无法扫描的时间值。
			var admin db.TableUser
			if err := d.Where("username = ?", "admin").First(&admin).Error; err != nil {
				t.Fatalf("读取初始管理员失败: %v", err)
			}
			verifyUnsetLoginTime(t, d)
			var before []struct{ ID, FullName, Status, Password string }
			if err := d.Table("kb_u_user").Select("id, full_name, status, password").Where("username = ?", "admin").Order("id").Scan(&before).Error; err != nil {
				t.Fatal(err)
			}
			if err := ddl.Run(d, string(tc.cfg.SQLMode), ""); err != nil {
				t.Fatalf("执行 DDL 失败: %v", err)
			}
			// 重启时忽略初始化口令，不允许覆盖已有管理员凭据。
			if err := ddl.Run(d, string(tc.cfg.SQLMode), "ignored-on-restart"); err != nil {
				t.Fatalf("DDL 二次执行（幂等）失败: %v", err)
			}
			var after []struct{ ID, FullName, Status, Password string }
			if err := d.Table("kb_u_user").Select("id, full_name, status, password").Where("username = ?", "admin").Order("id").Scan(&after).Error; err != nil {
				t.Fatal(err)
			}
			if len(before) != 1 || before[0].Password == "" || !slices.Equal(before, after) {
				t.Fatal("seed replay changed existing administrator data")
			}
			assertTables(t, d, tc.cfg.SQLMode)
		})
	}
}

// assertTables 校验业务表都已建立，且初始 admin 用户已写入。
func assertTables(t *testing.T, d *gorm.DB, mode config.SQLMode) {
	t.Helper()
	var n int64
	for _, tbl := range db.AllTables() {
		if err := d.Table(tbl).Count(&n).Error; err != nil {
			t.Errorf("表 %s 不可访问: %v", tbl, err)
			continue
		}
		t.Logf("表 %-28s 行数 %d", tbl, n)
	}
	// kb_cluster_sync_data_deleted 不在 AllTables（它是历史归档表），单独确认
	if err := d.Table("kb_cluster_sync_data_deleted").Count(&n).Error; err != nil {
		t.Errorf("归档表 kb_cluster_sync_data_deleted 不可访问: %v", err)
	}
	// 初始 admin 用户
	var admins int64
	if err := d.Table("kb_u_user").Where("username = ?", "admin").Count(&admins).Error; err != nil {
		t.Errorf("查询初始用户失败: %v", err)
	}
	if admins == 0 {
		t.Errorf("初始 admin 用户缺失")
	}
}

// TestSoftDelete 验证整型软删除：删除后默认查询不可见，Unscoped 可见。
func TestSoftDelete(t *testing.T) {
	if os.Getenv("KB_TEST_DSN") == "" {
		t.Skip("未设置 KB_TEST_DSN")
	}
	cfg := &config.Config{
		SQLMode:    config.SQLModeMySQL,
		DBDriver:   "mysql",
		DBURL:      "jdbc:" + os.Getenv("KB_TEST_DSN"),
		DBUser:     os.Getenv("KB_TEST_USER"),
		DBPassword: os.Getenv("KB_TEST_PASS"),
	}
	d, err := db.New(cfg)
	if err != nil {
		t.Fatalf("连接失败: %v", err)
	}
	u := db.TableUser{ID: "soft-delete-test", Username: new("sdt"), Source: "dao", Status: "active"}
	if err := d.Create(&u).Error; err != nil {
		t.Fatalf("插入失败: %v", err)
	}
	if err := d.Where("id = ?", u.ID).Delete(&db.TableUser{}).Error; err != nil {
		t.Fatalf("软删除失败: %v", err)
	}
	var cnt int64
	d.Model(&db.TableUser{}).Where("id = ?", u.ID).Count(&cnt)
	if cnt != 0 {
		t.Errorf("软删除后默认查询仍可见（count=%d）", cnt)
	}
	d.Unscoped().Model(&db.TableUser{}).Where("id = ?", u.ID).Count(&cnt)
	if cnt != 1 {
		t.Errorf("Unscoped 查询不可见（count=%d）", cnt)
	}
	d.Unscoped().Where("id = ?", u.ID).Delete(&db.TableUser{})
}

// verifyUnsetLoginTime exercises the actual database default (ORM inserts may set NULL explicitly).
func verifyUnsetLoginTime(t *testing.T, d *gorm.DB) {
	t.Helper()
	tx := d.Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	defer tx.Rollback()
	const id = "ddl-unset-login-time"
	if err := tx.Exec("INSERT INTO kb_u_user (id, username, status) VALUES (?, ?, ?)", id, id, "active").Error; err != nil {
		t.Fatal(err)
	}
	var user db.TableUser
	if err := tx.Where("username = ?", id).First(&user).Error; err != nil {
		t.Fatal(err)
	}
	if user.LastLoginTime != nil {
		t.Fatalf("新用户不应已有登录时间，实际为 %v", user.LastLoginTime)
	}
}
