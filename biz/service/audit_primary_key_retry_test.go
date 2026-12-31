package service

// #171 回归：审计事件主键冲突（多副本同毫秒极小概率碰撞）必须重试，
// 不能让审计事件静默丢失。

import (
	"errors"
	"testing"
	"time"

	"github.com/tuxbuddy/kubuddy-service/pkg/db"
)

func TestAuditDuplicateKeyErrorMatrix(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"mysql", errors.New("Error 1062 (23000): Duplicate entry 'abc' for key 'kb_audit_event_202612.PRIMARY'"), true},
		{"postgres", errors.New("ERROR: duplicate key value violates unique constraint \"kb_audit_event_202612_pkey\""), true},
		{"sqlite", errors.New("constraint failed: UNIQUE constraint failed: kb_audit_event_202612.id (2067)"), true},
		{"other", errors.New("connection refused"), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := auditDuplicateKeyError(tc.err); got != tc.want {
				t.Errorf("auditDuplicateKeyError(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}

// TestAuditInsertRetriesOnPrimaryKeyCollision 给一条与既有行相同主键的审计事件，
// auditInsert 应重新生成主键后成功落库，且新行保留原 event_id / request_id。
func TestAuditInsertRetriesOnPrimaryKeyCollision(t *testing.T) {
	s := newAuditQueryServices(t)
	table := "kb_audit_event_202608"
	prepareAuditMonthTable(t, s, table)
	ts := time.Date(2026, 8, 5, 8, 0, 0, 0, time.UTC)
	seedAuditRow(t, s, table, "dup-id", ts, nil)

	row := &db.TableAuditEvent{
		ID:        "dup-id",
		RequestID: "req-retry",
		AppName:   "KubuddyServer",
		ReqTime:   &ts,
	}
	if err := s.auditInsert(row); err != nil {
		t.Fatalf("主键冲突应重试成功，实际失败: %v", err)
	}
	if row.ID == "dup-id" || row.ID == "" {
		t.Fatalf("重试后主键应重新生成，实际 %q", row.ID)
	}
	if row.EventID == nil || len(*row.EventID) != 36 {
		t.Fatalf("重试后仍应生成 UUID event_id，实际 %v", row.EventID)
	}
	var count int64
	if err := s.DB.Table(table).Where("request_id = ?", "req-retry").Count(&count).Error; err != nil {
		t.Fatalf("查询落库行失败: %v", err)
	}
	if count != 1 {
		t.Fatalf("重试后的审计事件应落库 1 行，实际 %d", count)
	}
}
