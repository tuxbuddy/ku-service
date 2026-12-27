package test

import (
	"strings"
	"testing"
)

// The harness never supplies a built-in database password.
func TestE2EDSNNormalDefault(t *testing.T) {
	for _, key := range []string{
		"KB_TEST_HOST",
		"KB_TEST_MYSQL_PORT",
		"KB_TEST_PG_PORT",
		"KB_TEST_USER",
		"KB_TEST_PASS",
		"KB_TEST_DB",
		"KB_TEST_MYSQL_USER",
		"KB_TEST_MYSQL_PASS",
		"KB_TEST_MYSQL_DB",
		"KB_TEST_PG_USER",
		"KB_TEST_PG_PASS",
		"KB_TEST_PG_DB",
	} {
		t.Setenv(key, "")
	}

	const wantMySQL = "mysql://kubuddy:@127.0.0.1:13306/kubuddy"
	if got := mysqlTestDSN(); got != wantMySQL {
		t.Errorf("默认 MySQL DSN 变了:\n got = %q\nwant = %q", got, wantMySQL)
	}

	const wantPG = "host=127.0.0.1 port=15432 user=kubuddy password= dbname=kubuddy sslmode=disable"
	if got := postgresTestDSN(); got != wantPG {
		t.Errorf("默认 PostgreSQL DSN 变了:\n got = %q\nwant = %q", got, wantPG)
	}
}

// TestE2EDSNNormalOverride 钉住「环境变量可配」这一新增能力本身：
// 端口/主机/账号任一被覆盖时，DSN 必须跟着变；
// 典型场景是本机 13306 被别的进程占用（实测撞过 fuxi 的 port-forward），
// 此时用 KB_TEST_MYSQL_PORT 指向空闲端口即可跑通，而不是留下一个假红。
func TestE2EDSNNormalOverride(t *testing.T) {
	// 先清掉「按库覆盖」那组变量：本用例验证的是**通用变量**的生效路径，
	// 而按库变量的优先级更高，若它在环境里带着值，通用变量就轮不到生效
	//（外部环境残留会让本用例报红——这正是要避免的假红）。
	for _, key := range []string{
		"KB_TEST_MYSQL_USER",
		"KB_TEST_MYSQL_PASS",
		"KB_TEST_MYSQL_DB",
		"KB_TEST_PG_USER",
		"KB_TEST_PG_PASS",
		"KB_TEST_PG_DB",
	} {
		t.Setenv(key, "")
	}
	t.Setenv("KB_TEST_HOST", "127.0.0.1")
	t.Setenv("KB_TEST_MYSQL_PORT", "13307")
	t.Setenv("KB_TEST_PG_PORT", "25432")
	t.Setenv("KB_TEST_USER", "u2")
	t.Setenv("KB_TEST_PASS", "p2")
	t.Setenv("KB_TEST_DB", "d2")

	gotMySQL := mysqlTestDSN()
	if !strings.Contains(gotMySQL, ":13307/") {
		t.Errorf("KB_TEST_MYSQL_PORT 未生效: %q", gotMySQL)
	}
	if !strings.Contains(gotMySQL, "u2:p2@") {
		t.Errorf("KB_TEST_USER/KB_TEST_PASS 未生效: %q", gotMySQL)
	}
	if !strings.Contains(gotMySQL, "/d2") {
		t.Errorf("KB_TEST_DB 未生效: %q", gotMySQL)
	}

	gotPG := postgresTestDSN()
	if !strings.Contains(gotPG, "port=25432") {
		t.Errorf("KB_TEST_PG_PORT 未生效: %q", gotPG)
	}
	if !strings.Contains(gotPG, "user=u2") || !strings.Contains(gotPG, "password=p2") {
		t.Errorf("KB_TEST_USER/KB_TEST_PASS 未生效: %q", gotPG)
	}
	if !strings.Contains(gotPG, "dbname=d2") {
		t.Errorf("KB_TEST_DB 未生效: %q", gotPG)
	}

	// 按库覆盖优先于通用变量：两个库账号不同的真实场景。
	t.Setenv("KB_TEST_MYSQL_USER", "mu")
	t.Setenv("KB_TEST_MYSQL_PASS", "mp")
	t.Setenv("KB_TEST_MYSQL_DB", "md")
	t.Setenv("KB_TEST_PG_USER", "pu")
	t.Setenv("KB_TEST_PG_PASS", "pp")
	t.Setenv("KB_TEST_PG_DB", "pd")

	gotMySQL = mysqlTestDSN()
	if !strings.Contains(gotMySQL, "mu:mp@") || !strings.Contains(gotMySQL, "/md") {
		t.Errorf("按库覆盖未生效: %q", gotMySQL)
	}
	gotPG = postgresTestDSN()
	if !strings.Contains(gotPG, "user=pu") || !strings.Contains(gotPG, "password=pp") {
		t.Errorf("按库覆盖未生效: %q", gotPG)
	}
	if !strings.Contains(gotPG, "dbname=pd") {
		t.Errorf("按库覆盖未生效: %q", gotPG)
	}
}
