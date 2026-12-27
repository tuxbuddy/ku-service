package ddl

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/oekit/gormx/sqlitedrv"
)

func TestValidateChecksIdentityAndCompletenessWithoutWriting(t *testing.T) {
	d, err := sqlitedrv.Open(fmt.Sprintf("file:baseline_%d?mode=memory&cache=shared", time.Now().UnixNano()))
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := d.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	exec := func(sql string, args ...any) {
		t.Helper()
		if err := d.Exec(sql, args...).Error; err != nil {
			t.Fatal(err)
		}
	}
	assertRefused := func() {
		t.Helper()
		if err := Validate(d); !errors.Is(err, ErrSchema) {
			t.Fatalf("unexpected validation result %v", err)
		}
	}
	assertRefused()
	exec("CREATE TABLE kb_u_user (id TEXT PRIMARY KEY)")
	exec("INSERT INTO kb_u_user VALUES ('sentinel')")
	assertRefused()
	tables, err := tableSet(d)
	if err != nil || len(tables) != 1 || !tables["kb_u_user"] {
		t.Fatalf("changed schema %v, %v", tables, err)
	}
	exec("CREATE TABLE kb_schema_version (product TEXT PRIMARY KEY, version INTEGER NOT NULL)")
	exec("INSERT INTO kb_schema_version VALUES ('other',?)", schemaVersion)
	assertRefused()
	exec("UPDATE kb_schema_version SET product = 'kubuddy'")
	assertRefused()
	required, err := files.ReadFile("tables.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range strings.Fields(string(required)) {
		if name != "kb_u_user" {
			exec("CREATE TABLE " + name + " (id TEXT PRIMARY KEY)")
		}
	}
	if err := Validate(d); err != nil {
		t.Fatal(err)
	}
	for _, version := range []int{0, schemaVersion + 1} {
		exec("UPDATE kb_schema_version SET version = ?", version)
		assertRefused()
		var got int
		if err := d.Raw("SELECT version FROM kb_schema_version").Scan(&got).Error; err != nil || got != version {
			t.Fatalf("changed version %d, %v", got, err)
		}
	}
	var id string
	if err := d.Raw("SELECT id FROM kb_u_user").Scan(&id).Error; err != nil || id != "sentinel" {
		t.Fatalf("changed row %q, %v", id, err)
	}
}
