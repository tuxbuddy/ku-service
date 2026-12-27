// Package ddl installs the KuBuddy schema in an empty database.
// An existing database is only read and verified. No upgrade SQL is run.
package ddl

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"hash/fnv"
	"strings"

	"github.com/oekit/gormx"
	"github.com/oekit/gormx/migrate"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

//go:embed mysql/install/*.sql postgre/install/*.sql seed.sql tables.txt
var files embed.FS

const schemaVersion = 1

// ErrSchema is returned before writing to an unrecognized or partial schema.
var ErrSchema = errors.New("数据库不是完整的 KuBuddy 0.6 安装，请使用独立空库，不支持原地升级")

// Run serializes first startup on one physical connection. The password is
// required only for a new database and cannot reset an existing administrator.
func Run(d *gorm.DB, sqlMode, initialPassword string) error {
	target := ddlTarget(sqlMode)
	if d == nil || d.Dialector == nil {
		return errors.New("未连接数据库")
	}
	matchesDriver := (target == "mysql" && d.Name() == "mysql") || (target == "postgre" && d.Name() == "postgres")
	if !matchesDriver {
		return fmt.Errorf("数据库类型与安装脚本不一致: %q / %q", sqlMode, d.Name())
	}
	h := fnv.New64a()
	_, _ = h.Write([]byte(ddlLockKey(d, target)))
	return gormx.RunWithAdvisoryLock(context.Background(), d, int64(h.Sum64()), func(tx *gorm.DB) error {
		tables, err := tableSet(tx)
		if err != nil {
			return err
		}
		if len(tables) != 0 {
			return validateTables(tx, tables)
		}
		if strings.TrimSpace(initialPassword) == "" || len(initialPassword) > 72 {
			return errors.New("首次安装必须设置 KUBUDDY_ADMIN_DEFAULT_PASSWORD，不能为空或超过 72 字节")
		}
		passwordHash, err := bcrypt.GenerateFromPassword([]byte(initialPassword), bcrypt.DefaultCost)
		if err != nil {
			return fmt.Errorf("初始化管理员凭据失败: %w", err)
		}
		install := func(conn *gorm.DB) error {
			return installBaseline(conn, target, string(passwordHash))
		}
		if target == "postgre" {
			return tx.Transaction(install)
		}
		// MySQL commits DDL implicitly. A failed install leaves no valid
		// marker, so a later start refuses to write into a partial database.
		return install(tx)
	})
}

func installBaseline(tx *gorm.DB, target, passwordHash string) error {
	if err := runFile(tx, target+"/install/1-create-tables.sql"); err != nil {
		return err
	}
	if err := tx.Exec(`INSERT INTO kb_u_user
		(id, username, full_name, email, password, user_expiry_date, status)
		VALUES ('00000000001', 'admin', '系统管理员', '', ?, '2099-12-31', 'enabled')`, passwordHash).Error; err != nil {
		return fmt.Errorf("初始化管理员失败: %w", err)
	}
	if err := runFile(tx, "seed.sql"); err != nil {
		return err
	}
	if err := tx.Exec(`CREATE TABLE kb_schema_version (
		product VARCHAR(32) PRIMARY KEY, version INTEGER NOT NULL)`).Error; err != nil {
		return err
	}
	if err := tx.Exec("INSERT INTO kb_schema_version (product, version) VALUES (?, ?)", "kubuddy", schemaVersion).Error; err != nil {
		return err
	}
	return Validate(tx)
}

func runFile(d *gorm.DB, name string) error {
	raw, err := files.ReadFile(name)
	if err != nil {
		return err
	}
	stmts, err := migrate.SplitStatements(string(raw))
	if err != nil {
		return err
	}
	for i, sql := range stmts {
		if err := d.Exec(sql).Error; err != nil {
			return fmt.Errorf("%s 第 %d 条语句: %w", name, i+1, err)
		}
	}
	return nil
}

func tableSet(d *gorm.DB) (map[string]bool, error) {
	names, err := d.Migrator().GetTables()
	if err != nil {
		return nil, fmt.Errorf("检查数据库表失败: %w", err)
	}
	tables := make(map[string]bool, len(names))
	for _, name := range names {
		tables[name] = true
	}
	return tables, nil
}

// Validate is also mandatory for externally provisioned databases (-skip-ddl).
func Validate(d *gorm.DB) error {
	tables, err := tableSet(d)
	if err != nil {
		return err
	}
	return validateTables(d, tables)
}

func validateTables(d *gorm.DB, tables map[string]bool) error {
	if !tables["kb_schema_version"] {
		return ErrSchema
	}
	var version int
	if err := d.Raw("SELECT version FROM kb_schema_version WHERE product = ?", "kubuddy").Scan(&version).Error; err != nil {
		return fmt.Errorf("%w: %w", ErrSchema, err)
	}
	if version != schemaVersion {
		return fmt.Errorf("%w: schema %d", ErrSchema, version)
	}
	required, err := files.ReadFile("tables.txt")
	if err != nil {
		return err
	}
	for name := range strings.FieldsSeq(string(required)) {
		if !tables[name] {
			return fmt.Errorf("%w: 缺少 %s", ErrSchema, name)
		}
	}
	return nil
}

func ddlTarget(sqlMode string) string {
	if sqlMode == "opengauss" {
		return "postgre"
	}
	return sqlMode
}

func ddlLockKey(d *gorm.DB, sqlMode string) string {
	base := "kubuddy-ddl-" + sqlMode
	if d != nil {
		if dbName := strings.TrimSpace(d.Migrator().CurrentDatabase()); dbName != "" {
			return base + "-" + dbName
		}
	}
	return base
}
