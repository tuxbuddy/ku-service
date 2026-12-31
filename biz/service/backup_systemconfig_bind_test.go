package service

// #169 回归：快照含 systemConfigs 时，导入请求必须能通过 handler 的绑定阶段。
//
// 缺陷根因：idl/backup.thrift 的 KubuddyConfigSnapshotSystemConfig.data 是
// map<string,string>，handler 用生成模型 BindLoose 绑定请求体；导出侧
// snapshotSystemConfigOut.Data 却是 json.RawMessage（值含 number/bool/array）
// ⇒ JSON 解码失败 ⇒ 绑定阶段统一 400 Failed to read request，请求到不了业务层。
//
// 本用例从导出的快照出发，覆盖「生成模型绑定」与「原样 dryRun 导入」两步。

import (
	"encoding/json"
	"reflect"
	"testing"

	backupmodel "github.com/tuxbuddy/kubuddy-service/model/backup"
)

// TestBackupSnapshotWithSystemConfigsBindsAndDryRunUnchanged 钉住：
// 导出 systemConfigs（含 number/bool/float/array/嵌套对象）→ 序列化为导入请求
// → 生成模型绑定成功 → 原样 dryRun 导入 200 且对应条目判定 unchanged。
func TestBackupSnapshotWithSystemConfigsBindsAndDryRunUnchanged(t *testing.T) {
	s := newBackupImportServices(t)
	const uid = "00000000200" // ConfigClusterSync（可导入白名单内）
	const value = `{"threadCorePoolSize":10,"enabled":true,"ratio":0.5,"names":["a","b"],"nested":{"k":"v"}}`
	insertSystemConfig(t, s, uid, "ConfigClusterSync", value)

	spec := &snapshotSpecOut{}
	if err := s.exportSnapshotSystemConfigs(spec); err != nil {
		t.Fatalf("导出 systemConfigs 失败: %v", err)
	}
	snapshot := &snapshotOut{
		ApiVersion: "kubuddy.cn/v1",
		Kind:       "KubuddyConfigSnapshot",
		Metadata:   &snapshotMetadataOut{Sections: []string{backupSectionSystemCfg}},
		Spec:       spec,
	}
	raw, err := json.Marshal(map[string]any{
		"snapshot":  snapshot,
		"mode":      "merge",
		"dryRun":    true,
		"overwrite": false,
	})
	if err != nil {
		t.Fatalf("序列化导入请求失败: %v", err)
	}

	// 对照 BindLoose：先走 Jackson 标量改写，再按生成模型做 JSON 绑定。
	body := raw
	reqType := reflect.TypeFor[backupmodel.BackupControllerImportSnapshotReq]()
	if coerced, ok := jacksonCoerceBody(raw, reqType); ok {
		body = coerced
	}
	var req backupmodel.BackupControllerImportSnapshotReq
	if err := json.Unmarshal(body, &req); err != nil {
		t.Fatalf("生成模型无法绑定 systemConfigs.data: %v (body=%s)", err, body)
	}
	if req.Snapshot == nil || req.Snapshot.Spec == nil || len(req.Snapshot.Spec.SystemConfigs) != 1 {
		t.Fatalf("绑定后缺少 systemConfigs: %+v", req.Snapshot)
	}
	item := req.Snapshot.Spec.SystemConfigs[0]
	var boundData map[string]any
	if err := json.Unmarshal([]byte(item.GetData()), &boundData); err != nil {
		t.Fatalf("绑定后的 GetData 不是合法 JSON: %v (%q)", err, item.GetData())
	}
	if boundData["threadCorePoolSize"] != float64(10) || boundData["enabled"] != true {
		t.Fatalf("绑定后 data 值失真: %+v", boundData)
	}
	if nested, ok := boundData["nested"].(map[string]any); !ok || nested["k"] != "v" {
		t.Fatalf("绑定后嵌套对象丢失: %+v", boundData["nested"])
	}

	// 业务层按原始 body 重新解析（importSnapshot 的真实路径）并 dryRun。
	var request struct {
		Snapshot *snapshotOut `json:"snapshot"`
		Mode     string       `json:"mode"`
		DryRun   bool         `json:"dryRun"`
	}
	if err := json.Unmarshal(raw, &request); err != nil {
		t.Fatalf("业务层解析导入请求失败: %v", err)
	}
	result, err := s.applySnapshot(request.Snapshot, "merge", true, false)
	if err != nil {
		t.Fatalf("dryRun 导入失败: %v", err)
	}
	got := findImportItem(result, backupSectionSystemCfg, uid)
	if got == nil {
		t.Fatalf("差异清单缺少 %s: %+v", uid, result.Items)
	}
	if got.Action != backupActionUnchanged {
		t.Fatalf("原样快照的系统配置 action = %q, want %q", got.Action, backupActionUnchanged)
	}
}
