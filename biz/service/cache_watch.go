package service

// 跨实例缓存失效的通用轮询骨架（#166 系统配置 / #168 权限缓存共用）。
//
// 背景：本仓的读缓存（sysconf.Store、pkg/auth 的 authorityCache、菜单缓存）都是
// 进程内缓存，写方只驱逐本进程；多副本部署下其它副本必须通过共享存储感知变化。
// 本仓不假设 Redis 一定可用（默认 cache.provider=caffeine），因此统一用
// 「DB 指纹轮询」作为跨实例失效通道：周期读取受影响表的指纹，变化即调用本实例的
// 失效回调。每个副本都运行、不受 leader 门控（失效只作用于本进程）。

import (
	"context"
	"time"
)

// watchFingerprint 周期性计算指纹，发现与上次不同即调用 onChange。
//
// 首次读取失败不视为变化（had=false）：等拿到首个正常指纹后才开始比对；
// 运行中读取失败（DB 暂不可用）保持上次指纹，下一拍重试。
func watchFingerprint(
	ctx context.Context,
	interval time.Duration,
	fingerprint func() (string, error),
	onChange func(),
) {
	last, err := fingerprint()
	had := err == nil
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		fp, err := fingerprint()
		if err != nil {
			continue
		}
		if had && fp != last {
			onChange()
		}
		last, had = fp, true
	}
}
