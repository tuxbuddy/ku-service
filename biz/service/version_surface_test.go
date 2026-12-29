package service

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/tuxbuddy/kubuddy-service/pkg/version"
)

// TestDiagnosticsPlatformVersionSurface 钉住诊断接口 platform 的键面。
func TestDiagnosticsPlatformVersionSurface(t *testing.T) {
	p := &diagnosticsPlatformOut{
		Version:         version.Version(),
		CacheProvider:   "memory",
		SchedulerLeader: true,
	}
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatalf("序列化失败: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("反序列化失败: %v", err)
	}

	if got, ok := m["version"]; !ok || got != version.Version() {
		t.Fatalf("platform.version = %v（存在=%v），期望 %q", got, ok, version.Version())
	}
	if _, ok := m["productVersion"]; ok {
		t.Fatalf("platform 里仍有 productVersion 键（期望整键删除）: %s", raw)
	}
	if strings.Contains(string(raw), "v4.3.3.0") {
		t.Fatalf("对外响应里出现了上游基线 %q: %s",
			"v4.3.3.0", raw)
	}
}

// TestSnapshotMetadataVersionKeyRenamed 钉住备份导出的 metadata 版本键。
func TestSnapshotMetadataVersionKeyRenamed(t *testing.T) {
	m := &snapshotMetadataOut{
		Name:           "kubuddy-config-snapshot",
		KubuddyVersion: version.Version(),
	}
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("序列化失败: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("反序列化失败: %v", err)
	}

	if got, ok := out["kubuddyVersion"]; !ok || got != version.Version() {
		t.Fatalf("metadata.kubuddyVersion = %v（存在=%v），期望 %q", got, ok, version.Version())
	}
	if _, ok := out["kuboardVersion"]; ok {
		t.Fatalf("metadata 里仍有 kuboardVersion 键（期望改名）: %s", raw)
	}
	if strings.Contains(string(raw), "v4.3.3.0") {
		t.Fatalf("对外响应里出现了上游基线 %q: %s", "v4.3.3.0", raw)
	}
}

// TestServiceVersionIsProductVersion 钉住 service.Version() 的语义：
// 它是**对外版本号**（产品版本），不是上游基线。
func TestServiceVersionIsProductVersion(t *testing.T) {
	if got := Version(); got != version.Version() {
		t.Fatalf("service.Version() = %q，期望 %q", got, version.Version())
	}
	if got := Version(); got == "v4.3.3.0" {
		t.Fatalf("service.Version() 返回了上游基线 %q", got)
	}
	if !strings.HasPrefix(Version(), "v") {
		t.Fatalf("产品版本 %q 缺 v 前缀", Version())
	}
}
