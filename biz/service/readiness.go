package service

// 依赖就绪判定（/readyz 与 /status 使用）。
//
// # 为什么 liveness 静态、readiness 带依赖判定
//
// 依赖故障（DB/Redis 挂）若同时驱动 liveness ⇒ 实例被重启 ⇒ 依赖恢复前无限重启
// （重启风暴），而依赖故障并不需要重启进程来修复 ⇒ liveness 保持静态，
// readiness 才做依赖判定（不可用 ⇒ 不进流量，但进程留着）。

import (
	"context"
	"time"
)

// readinessTimeout 单次依赖探测的上限（与 Redis 发布命令的 3s 同量级）。
const readinessTimeout = 3 * time.Second

// dependencyReadiness 逐项探测依赖，返回 (逐项状态, 是否就绪)。
//
// DB 是硬依赖（本服务的状态全在库里）⇒ 不可用即不就绪。
// Redis **只在启用 Redis 通道时**才算依赖：未启用（caffeine / 单实例形态）时
// 它不是依赖，缺它不得把实例判成不就绪 —— 否则单机部署会永远 not_ready。
func (s *Services) dependencyReadiness(ctx context.Context) (map[string]string, bool) {
	checks := map[string]string{}
	ok := true

	dbCtx, cancel := context.WithTimeout(ctx, readinessTimeout)
	defer cancel()
	switch s.DB {
	case nil:
		checks["database"] = "missing"
		ok = false
	default:
		sqlDB, err := s.DB.DB()
		switch {
		case err != nil:
			checks["database"] = "error"
			ok = false
		case sqlDB.PingContext(dbCtx) != nil:
			checks["database"] = "unreachable"
			ok = false
		default:
			checks["database"] = "ok"
		}
	}

	if s.redisProbe != nil {
		rCtx, rCancel := context.WithTimeout(ctx, readinessTimeout)
		defer rCancel()
		if err := s.redisProbe.Ping(rCtx).Err(); err != nil {
			checks["redis"] = "unreachable"
			ok = false
		} else {
			checks["redis"] = "ok"
		}
	}

	return checks, ok
}
