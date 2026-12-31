package service

// #171 回归：多副本下 12 位短 uid 的生成不能因 worker 位固定而跨副本撞键。
//
// 复现：3 副本并发创建用户时出现 409 主键冲突，并导致审计事件因
// kb_audit_event_*.PRIMARY 冲突写入失败。

import (
	"strings"
	"sync"
	"testing"
)

// TestAuthUidBitsDistinctWorkersSeqAndTime 钉住 Snowflake 低 22 位切分：
// worker / 序号 / 毫秒任一不同都必须产出不同 id；且 worker 位不会越界污染。
func TestAuthUidBitsDistinctWorkersSeqAndTime(t *testing.T) {
	const now = int64(1798730000000)
	base := authUidBits(now, 1, 0)
	if base == authUidBits(now, 2, 0) {
		t.Fatal("同毫秒同序号、不同 worker 的 id 不应相同")
	}
	if base == authUidBits(now, 1, 1) {
		t.Fatal("同毫秒同 worker、不同序号的 id 不应相同")
	}
	if base == authUidBits(now+1, 1, 0) {
		t.Fatal("同 worker 同序号、不同毫秒的 id 不应相同")
	}
	// worker 位按 10-bit 掩码截断：越界值不能篡改高位时间。
	if authUidBits(now, 1, 0) != authUidBits(now, 1+1<<10, 0) {
		t.Fatal("worker id 应仅在低 10-bit 内生效")
	}
	// 初始随机 worker / 序号的取值范围。
	if authUidWorkerID < 0 || authUidWorkerID > authUidWorkerMask {
		t.Fatalf("authUidWorkerID = %d 超出 10-bit 范围", authUidWorkerID)
	}
	if authUidSeq < 0 || authUidSeq > authUidSeqMask {
		t.Fatalf("authUidSeq = %d 超出 12-bit 范围", authUidSeq)
	}
}

// TestAuthNextUidConcurrentUnique 钉住并发下单进程生成不重复且仍是合法 base36 形态。
func TestAuthNextUidConcurrentUnique(t *testing.T) {
	const workers, perWorker = 8, 250
	ids := make(chan string, workers*perWorker)
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for range perWorker {
				ids <- authNextUid()
			}
		})
	}
	wg.Wait()
	close(ids)

	seen := make(map[string]bool, workers*perWorker)
	for id := range ids {
		if id == "" || strings.Trim(id, authUidCharList) != "" {
			t.Fatalf("短 uid 不是合法 base36: %q", id)
		}
		if seen[id] {
			t.Fatalf("短 uid 重复: %q", id)
		}
		seen[id] = true
	}
	if len(seen) != workers*perWorker {
		t.Fatalf("唯一 id 数量 = %d, want %d", len(seen), workers*perWorker)
	}
}
