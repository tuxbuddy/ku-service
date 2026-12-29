# 受限观察能证明哪些对象身份

[kubuddy-service#150](https://github.com/tuxbuddy/kubuddy-service/issues/150) · [组织评审 #47](https://github.com/tuxbuddy/TuxBuddy/issues/47) · B05 · 2026-12-28 UTC

**结论**　0.6.2 能在指定登记记录和观察策略内返回一棵带 UID 的工作负载树。跨实例的集群身份、事件发生时的绑定以及发起人的双边授权仍然缺少证据。保持两套入口独立，未开放引用的签发或兑换。

## 取值与归属

本次针对 [0.6.2 的服务实现](https://github.com/tuxbuddy/kubuddy-service/tree/b35bc35f1622765059930496e331b11b066417be)。使用测试专用观察身份，策略只准读取登记 reg-1、命名空间 work、Deployment web 的 app 容器。树权限须同时具备 deployments、replicasets、pods、services，事件另行授权。访问边界见[观察策略](deployment-observer.md)和 [RPC 分派](../biz/rpc/observer.go)。

| 要找的证据 | 实际可取得的值 | 可信范围或缺口 |
| --- | --- | --- |
| 来源实例、集群稳定 UID | 策略绑定 clusterId 和 apiServer。回包有 clusterId、clusterName | clusterId 是本地登记行的 ID。名称、TLS 地址和本地行号不能独立推出所连集群的全局身份。观察视图没有跨实例来源登记与锚点。交由 KuBuddy 登记流程补证 |
| 绑定版本和有效区间 | 策略有 expires，服务端逐请求核准 | 策略过期时间只约束该观察身份。关联双方需另存带版本的绑定和历史有效区间。表的资源版本、同步时间均不能替代 |
| 范围、根对象 | root.data.metadata.namespace、uid 和 live.metadata.uid 为 work、d-1、d-1。root.rollout.container 为 app | 缓存与实时根须一致。root.id 是缓存行号。缺根或根变化时整次结果不可用 |
| 受控子对象 | replicaSets[].uid 为 r-1，deploymentUID 为 d-1。pods[].uid 为 p-1，replicaSetUID 为 r-1，deploymentUID 为 d-1 | 同时核对命名空间和控制者链。rollout.pods 的简表没有独立 Pod UID。树中缺少所选 UID 就停止该对象的关联 |
| 时间 | root.rollout.syncedAt、observedAt 为 Unix 秒 | 前者是同步记录，后者是实时读取的起点。多次 LIST 并非同一事务。事件时间由单独的事件授权与数据证明，入库时间由证据接收方记录 |
| 节点和容器 | pods[].nodeName 为 node-a，能读到目标镜像 | 缺少节点 UID、宿主 UUID 及运行时容器 ID。输入中即使有 containerID，观察明细也不外送。由节点采集和 Manage 的历史证据另证 |
| 用户 | 观察凭据限资源、命名空间和目标 | 机器观察授权不会授予某个人主机访问权。当前用户、历史范围、目标站点与会话仍需两侧核准 |

## 可复验的结果

[身份回归测试](../biz/rpc/observer_binding_test.go) 直接调用受限 RPC 分支，逐次解析内存中的测试策略。SQLite 临时库保留同步任务和根对象，回环 HTTPS 服务只提供限定路径的分页 GET。相同身份读取前后均无外部集群、真实用户或通用读凭据参与。表中为内部结果，外部未授权页面统一显示不可用。

| 输入 | 结果 |
| --- | --- |
| 授权完整，缓存根与实时根一致 | 只得到 work 内 d-1 → r-1 → p-1，包含同步及观察时间，不含测试凭据和运行时容器 ID |
| 只有 deployments，或请求授权外目标 | Forbidden，无明细，零上游调用。通用集群枚举同样拒绝 |
| 成功读取后移除策略 | 相同调用上下文再次请求返回 Unauthorized，无上游调用。现有策略轮换测试另校验仅撤销一个调用方时其他调用方不受影响 |
| 同名 Pod 变为 p-2，节点改为 node-b | 再读只得到新 UID 和新节点名，旧选择 p-1 必须作废。旧告警不能用当前树重建 |
| Pod 的控制者 UID 改变但名称仍相同 | 授权根仍可读，明细和简表都不返回该 Pod。空集合不能证明健康 |
| 实时根改为 d-2，或 Pod UID 为空 | 受限树整体不可用，无部分结果 |
| 移除 reg-1，新建同名同地址 reg-2，连对象 UID 也相同 | 原策略请求 reg-1 无可用树，请求 reg-2 被拒。显式更新授权后才可读取 reg-2。该实验没有证明两个登记对应同一物理集群 |

在仓库根目录复跑，使用 go.mod 指定的工具链。

```sh
GOWORK=off go test -count=1 ./biz/rpc ./biz/service \
  -run 'Test(Observer|Observe|AggregateTree|DeleteClusterPhysically)'
```

本次只验证受限分支、数据库过滤和脱敏视图。测试以隔离数据重建登记记录，未执行集群导入向导。没有经过线上 RPC 网络、浏览器、双集群部署或 Manage 身份兑换。B08 另测双集群真值，C04 须等 L2 采纳和 B08 通过，届时仍须验证撤权、重放、过期、错收方和停用。
