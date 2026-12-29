# C04 · 在哪些情况下必须停止跨站查证

[原议题 #150](https://github.com/tuxbuddy/kubuddy-service/issues/150) · [评审 #47](https://github.com/tuxbuddy/TuxBuddy/issues/47) · [Manage #162](https://github.com/tuxbuddy/manage-service/issues/162) · [用户往返 #120](https://github.com/tuxbuddy/kubuddy-frontend/issues/120)

**仅用于离线评审。** [RFC-0004](https://github.com/tuxbuddy/TuxBuddy/blob/af032d52e74768257862be575b089d9a28677c8c/docs/RFCs/RFC-0004-workload-host-evidence.md) 和[用户身份草案](https://github.com/tuxbuddy/TuxBuddy/blob/af032d52e74768257862be575b089d9a28677c8c/docs/RFCs/RFC-0005-user-identity.md) 均待采纳。可试点的版本集合为空。未签发票据，没有请求入口、服务调用、权限变更或部署开关。原站仍可独立查看授权对象。

## 如何读这些数据

- 源输入为 [B08 的原始记录](https://github.com/tuxbuddy/deploy/blob/41e7f468d8e8cbdc6f24dc4b9830d9755ec82146/scripts/ci/b08/sample.json)。该试验用 KuBuddy 0.6.2、Go SDK v0.10.1 与两个独立 kind 集群。`observations.json` 从 SDK 取各级 UID 和登记号，从试验记录取来源代号、集群锚点及采样窗口。事件时刻取节点观测时间。均为 UTC 纳秒，窗口左闭右开。离线复核的锚点不是生产环境身份凭据。
- `fixture-a/b` 绑定版本、已核准的主体关系、用户会话、权限和服务受众均为假设。两个产品须独立鉴权，不按同名或邮箱配对。每次选择和消费重新核准。`Attempt` 是进程内测试对象，不生成引用字符串。演算取原会话、原权限、绑定截止和 60 秒中最早者，使用相对时钟。现场时钟、跨进程单次消费、账号映射及撤权投递尚未验证。
- [逐项结果](handoffs.json)供消费方做同一批对照。正例只保留最小选择条件，验收脚本另持有内部决策日志。拒绝项不带选择条件，对外展示均为“不可用”。关联号取合成场景名，内部原因不能送往浏览器。未保存令牌、真实账号、主机字段或实际工作负载数据。
- 测试刻意模拟当前可访问的历史身份链。若选择后发现根、Pod、授权或来源变化，旧选择失败。能否回查原快照还取决于事件发生时的唯一绑定、两站的历史权限及主机采样。没有这些证据时禁止按当前名称、IP 或新 Pod 补齐。

| 检查 | 实测结果 |
| --- | --- |
| 两集群同名对象、重建、调度变化、短生命周期和授权恢复 | 9/9 离线选择与源记录对应 |
| 错误接收方、权限变化、过期、复用、响应遗失、对象变化和停用等 | 24/24 统一不可用，拒绝输出不含选择条件 |
| 同一选择并发 40 次 | 1 次取得结果，39 次因已消费拒绝 |
| 站点关闭及重新启用 | 待处理选择停止，恢复后须重新选择。既有观察逻辑另用本地测试核验 |

## 复跑和退出

在仓库根目录用 Python 3.11 以上版本执行。核验器不会访问网络。最后一条可在已有 B08 固定文件时独立比对，`--write` 只用于从该固定输入重建。

```sh
python3 -B scripts/review/c04/replay.py
python3 -B -m unittest discover -s scripts/review/c04
python3 -B scripts/review/c04/replay.py --b08 ../deploy/scripts/ci/b08/sample.json
```

原生权限和重导入测试见[独立观察回归](../../../docs/observer-identity.md)。这组演算没有建立真实信任链。复核结束即销毁进程内选择。未来如获采纳，停用时要先停签和拒兑，废止待处理选择、清空当前详情和迟到响应，核对两侧审计与原站只读行为。误归属、越权或撤权失败要立即停止试点。
