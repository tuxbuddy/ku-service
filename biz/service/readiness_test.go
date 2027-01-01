package service

import (
	"context"
	"testing"
)

// TestDependencyReadiness 钉住就绪判定的依赖口径：
//
//	DB 是硬依赖 ⇒ 不可用即不就绪；
//	Redis 只在启用 Redis 通道时才算依赖 ⇒ 未启用时不得出现 redis 项
//	（否则单机部署会永远 not_ready）。
func TestDependencyReadiness(t *testing.T) {
	t.Run("无 DB 句柄-不就绪", func(t *testing.T) {
		s := &Services{}
		checks, ok := s.dependencyReadiness(context.Background())
		if ok {
			t.Fatal("无 DB 句柄时不得判就绪")
		}
		if checks["database"] != "missing" {
			t.Fatalf("database=%q, want missing", checks["database"])
		}
		if _, has := checks["redis"]; has {
			t.Fatalf("未启用 Redis 通道时不得出现 redis 项: %v", checks)
		}
	})

	t.Run("DB 可用-就绪", func(t *testing.T) {
		d := newFixTestDB(t)
		s := &Services{DB: d}
		checks, ok := s.dependencyReadiness(context.Background())
		if !ok {
			t.Fatalf("DB 可用时应就绪，checks=%v", checks)
		}
		if checks["database"] != "ok" {
			t.Fatalf("database=%q, want ok", checks["database"])
		}
		if _, has := checks["redis"]; has {
			t.Fatalf("未启用 Redis 通道时不得出现 redis 项: %v", checks)
		}
	})
}
