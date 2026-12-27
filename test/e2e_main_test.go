package test

// Database integration tests use two dedicated, explicitly configured test databases.

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/tuxbuddy/kubuddy-service/pkg/config"
	"github.com/tuxbuddy/kubuddy-service/pkg/db"
	"github.com/tuxbuddy/kubuddy-service/pkg/ddl"
)

// TestMain 预置 schema 后再跑用例。
func TestMain(m *testing.M) {
	if os.Getenv("KB_TEST_DB") == "" && (os.Getenv("KB_TEST_MYSQL_DB") == "" || os.Getenv("KB_TEST_PG_DB") == "") {
		fmt.Fprintln(os.Stderr, "[e2e] 仅在显式设置 KB_TEST_DB 或分别指定两个专用测试库后运行")
		os.Exit(0)
	}
	for _, target := range []struct {
		name string
		cfg  *config.Config
	}{
		{"mysql", mysqlTestConfig()},
		{"postgres", postgresTestConfig()},
	} {
		if err := ensureTestSchema(target.cfg); err != nil {
			fmt.Fprintf(os.Stderr, "[e2e] %s 预置 schema 失败 %v\n", target.name, err)
			os.Exit(1)
		}
	}
	os.Exit(m.Run())
}

// mysqlTestConfig 构造 MySQL 模式的测试配置（DSN 与端口均可由环境变量覆盖）。
//
// ⚠ DBUser/DBPassword 必须与 DSN 里的账号**同源**：GORM 最终用的驱动 DSN 里
// user= 由 config.DBUser 决定（DSN 内嵌的账号会被它覆盖）——两者不一致时
// 会以「Access denied for user 'X'」的形式炸在连接阶段，而不是报错说配置矛盾。
func mysqlTestConfig() *config.Config {
	return &config.Config{
		SQLMode:  config.SQLModeMySQL,
		DBDriver: "mysql",
		DBURL:    "jdbc:" + mysqlTestDSN(),
		DBUser: testEnv("KB_TEST_MYSQL_USER",
			testEnv("KB_TEST_USER", defaultTestDBUser)),
		DBPassword: testEnv("KB_TEST_MYSQL_PASS",
			testEnv("KB_TEST_PASS", defaultTestDBPass)),
	}
}

// postgresTestConfig 构造 PostgreSQL 模式的测试配置。
//
// DBUser/DBPassword 与 DSN 同源（理由同 mysqlTestConfig 的注释）。
func postgresTestConfig() *config.Config {
	return &config.Config{
		SQLMode:  config.SQLModePostgre,
		DBDriver: "postgres",
		DBURL:    "jdbc:" + postgresTestDSN(),
		DBUser: testEnv("KB_TEST_PG_USER",
			testEnv("KB_TEST_USER", defaultTestDBUser)),
		DBPassword: testEnv("KB_TEST_PG_PASS",
			testEnv("KB_TEST_PASS", defaultTestDBPass)),
	}
}

// ensureTestSchema 连库并幂等执行 DDL；连不上时返回错误（由调用方决定是否致命）。
func ensureTestSchema(cfg *config.Config) error {
	d, err := db.New(cfg)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := db.Ping(ctx, d); err != nil {
		return err
	}
	return ddl.Run(d, string(cfg.SQLMode), "KuBuddy-Test-Only-Setup")
}
