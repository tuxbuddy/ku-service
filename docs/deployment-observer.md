# 为多个服务配置只读部署核对

适合发布中心与运维服务核对 Deployment 缓存和运行中的 Pod。每个调用方持有独立的观察凭据。服务端根据凭据固定一个集群、一个命名空间及每个 Deployment 的目标容器。调用方无法通过参数更改这些范围，也无法用该凭据列举集群、读取任意资源或变更计划。

`resources` 明确声明该身份可以读取的对象类型。最小授权为 `["deployments"]`。需要读取资源树时追加副本集、Pod 与 Service，事件可以独立追加。

要核对重建、重新导入和撤权后的身份，请参阅[字段与正反例](observer-identity.md)。

## 服务端策略

将 Secret 作为目录只读挂载到 `/var/run/secrets/kubuddy-observer`。服务端每次请求都读取 `policy.json`，其中只存令牌指纹、过期时间和授权范围。文件必须是 1 至 32 项的数组，上限 128 KiB。以下示例中的指纹和有效期需要由签发工具生成。

```json
[
  {
    "tokenSHA256": "<service-a 的令牌摘要>",
    "expires": 1800000000,
    "scope": {
      "clusterId": "cluster-1",
      "apiServer": "https://cluster.example:6443",
      "namespace": "web",
      "targets": {"api": "app", "web": "nginx"},
      "resources": ["deployments", "replicasets", "pods", "events", "services"]
    }
  },
  {
    "tokenSHA256": "<service-b 的令牌摘要>",
    "expires": 1800000000,
    "scope": {
      "clusterId": "cluster-1",
      "apiServer": "https://cluster.example:6443",
      "namespace": "jobs",
      "targets": {"worker": "worker"},
      "resources": ["deployments"]
    }
  },
  {
    "tokenSHA256": "<service-c 的令牌摘要>",
    "expires": 1800000000,
    "scope": {
      "clusterId": "cluster-1",
      "apiServer": "https://cluster.example:6443",
      "namespace": "fuxi",
      "targets": {"nexus": "nexus"},
      "configMaps": ["nexus-dev-preview"],
      "resources": ["deployments", "configmaps"]
    }
  }
]
```

- 每个令牌采用 `obs-` 加 16 位小写十六进制随机标识、一个点和 64 位小写十六进制随机秘密。使用密码学安全的随机源。指纹为令牌原始字节的 SHA-256 十六进制值，计算时不含换行。过期时间是 Unix 秒。
- `apiServer` 必须与平台记录完全一致，使用 HTTPS 且通过证书校验。只支持健康的 kubeconfig 导入集群。核对依赖已同步的 Deployment 缓存及服务端对目标命名空间下 ReplicaSet 和 Pod 的只读访问。
- `resources` 必须包含 `deployments`，可额外声明 `replicasets`、`pods`、`events`、`services`、`configmaps`。缺少明确授权、出现未知值或重复值时会拒绝整份策略。`configmaps` 必须与同一条授权的 `configMaps` 名称白名单同时出现：白名单是 1 到 32 个合法 ConfigMap 名，不得重复；未列出的名字不能读取。
- ReplicaSet、Pod、Event 的归属只按 ownerReference / involvedObject 判定：ReplicaSet 必须由目标 Deployment 直接控制，Pod 必须由这些 ReplicaSet 控制，Event 的 involvedObject 必须是 Deployment、ReplicaSet 或 Pod。名字前缀、应用标签与跨命名空间对象一律不算。Event 查询暂不覆盖 Service 对象。
- Service 没有指向 Deployment 的 ownerReference，因此按 Pod 选择器归属。选择器必须非空、命中至少一个属于目标资源树的 live Pod，并且不能命中同命名空间的任何非目标 Pod。空选择器、仅命中其它工作负载的 Service，以及与其它工作负载共享选择器的 Service 都不返回；一个 Service 命中多个已授权目标时在 `deploymentNames` 中列出。Pod 发生变化后，下一次查询会重新判定。
- 扩展查询按 `pageNum` / `pageSize` 分页，`pageSize` 在 1 到 1000 之间，`Total` 是过滤后的总数。`name` 是精确过滤（Event 按 `involvedObject.name`），不是模糊匹配。过滤后总量超过 1000 条按 50001 失败，不返回截断的资源树。分页读取 live 数据，两次请求之间对象可能变化。
- 返回体仍是脱敏视图：ReplicaSet 只含归属、副本数与时间戳；Pod 只含阶段、就绪、重启、节点、目标容器镜像与归属；Event 只含类型、原因、正文（4 KiB 截断）、次数、时间与 involvedObject；Service 只含类型、协议、端口号、名称、归属目标和时间戳。Service 的选择器、ClusterIP、externalIPs 与 targetPort，以及 sidecar、env、volume、secret 引用和原始对象均不外送。
- 每条授权最多包含 32 个 Deployment，每个 Deployment 最多返回 100 个 Pod。返回类型仅包含核对字段。缓存时间与 Pod 采样时间相互独立，缺失行代表未知状态。
- 重复的令牌指纹、未知字段、重复字段、无效范围或格式会导致整份策略被拒绝。已过期的合法条目只影响自身。不可通过给同一令牌再配一条记录来扩大它的权限。
- 使用同一个管理流程维护策略数组，签发或轮换时保留其他调用方的授权。

## 调用方

只向对应后端挂载自己的 `client.json`，文件示例如下。调用方通过既有 NNS 实例访问 `kubuddy-rpc`，默认端口 9090。无需打开 REST 机器凭据开关。凭据不得出现在前端、URL 或日志中。

```json
{"clusterId":"cluster-1","clusterName":"example","token":"<service-a 的完整令牌>"}
```

[Go SDK](https://github.com/tuxbuddy/kubuddy-sdk/tree/main/go) 通过 `ListK8sObjects` 发起查询。Deployment 核对请求固定集群 ID、`apps`、`deployments`、第一页和每页 32 项。其他资源均按需授权。

## 按目标读取资源树和事件

服务端 v0.6.6 与 [Go SDK v0.10.2](https://github.com/tuxbuddy/kubuddy-sdk/releases/tag/go/v0.10.2) 提供以下聚合读取。授权失败、目标变化、超时或缺少对象 UID 时停止本次读取，禁止改用权限更大的凭据。

| Go 调用 | `apiGroup` / `resource` | 策略 `resources` 必须包含 | 返回内容 |
| --- | --- | --- | --- |
| `GetWorkloadTree`、`GetWorkloadHealth` | `apps` / `workloadtrees` | `deployments`、`replicasets`、`pods`、`services` | 对应一个 Deployment 的同步缓存、实时根节点、关联的副本集、Pod 和 Service |
| `GetWorkloadEvents` | `apps` / `workloadevents` | `deployments`、`events` | 本次采样的目标 UID 和事件，空结果也保留目标 UID |

两项请求都传入策略固定的 `clusterId`，`name` 必须完整匹配已授权的 Deployment。`pageNum`、`pageSize` 均为 1，省略删除、排序等过滤条件。响应仅包含一项 `schema=1` 的 JSON，大小上限为 2 MiB。过大或无法完整读取时返回错误。不要将虚拟资源名写进 `scope.resources`，服务端会拒绝无法识别的授权。

资源树复用同一请求内的列表。仅取一页时，读取 Deployment、ReplicaSet、Pod 和 Service 各一次，历史视图直接使用返回的副本集。展开事件时独立读取 Deployment、ReplicaSet、Pod、Event 各一次。分页、重试都会增加请求数。副本集只能反映 Kubernetes 保留的修订，发布记录应从发布系统读取。

Kubernetes 不保证跨资源类型的全局原子快照。服务端校验缓存和实时对象的 UID，以及每条归属关系。SDK 分别返回同步时间和实时采样时间，默认同步上限 90 秒、采样上限 15 秒、时钟偏差 3 秒。调用方展示事件前还应比对本次事件的 `DeploymentUID` 和树根 UID。事件消息可能包含业务信息，项目视图可只展示类型、原因、次数、时间和归属名称。

## 按名实时读取 ConfigMap 与 Deployment

需要与刚写入的快照做 `resourceVersion` 严格相等核验时，同步缓存的采样时间无法满足要求。观察凭据提供两项直接向 apiserver 查询的只读能力，不读同步缓存，失败时也不回落到缓存。Deployment 使用按名字限定的 list 查询（fieldSelector=metadata.name），只需要集群导入身份的 list 权限；ConfigMap 使用按名单对象的 GET。

| Go 调用 | `apiGroup` / `resource` | 策略必须包含 | 返回内容 |
| --- | --- | --- | --- |
| `GetLiveDeployment` | `apps` / `deployments`（`name` 为 `targets` 中登记的 Deployment） | `deployments` | `metadata.uid`、`resourceVersion`、`generation`、`spec.replicas`、`spec.paused`、目标容器的镜像、`imagePullSecrets` 名称，以及 `status.observedGeneration`、`replicas`、`readyReplicas`、`availableReplicas`、`updatedReplicas`、`unavailableReplicas` |
| `GetConfigMap` | ``（core） / `configmaps`（`name` 为 `configMaps` 白名单中的名字） | `deployments`、`configmaps` 和 `configMaps` 名单 | `metadata.name`、`namespace`、`uid`、`resourceVersion` 与 `data` 原样返回 |

- 两项请求都只接受单条查询：`pageNum`、`pageSize` 均为 1，不得携带 `aliveType`、`orderBy`、`sortOrder`。名字不在授权范围、资源未授权或参数不符时，在访问 apiserver 前返回 Forbidden。
- 实时读取会核对响应的名称、命名空间、UID 与 `resourceVersion`，并拒绝重定向、非 200 响应和超大响应。Deployment 只保留目标容器，sidecar、环境变量与 Secret 内容不外送；`imagePullSecrets` 仅返回名称。ConfigMap 的 `data` 原样返回，调用方只应展示自己预期且已授权的键。
- 响应携带服务端 `observedAt`（Unix 秒）。缺少对象、响应不完整或读取失败时返回错误，调用方应停止比较，不要用缓存或上一次结果代替。

## 轮换和撤销

1. 为同一范围生成新令牌，先把新指纹追加到数组。等所有服务端实例读取到新策略。
2. 更新该调用方的 Secret，确认使用新令牌能够核对原有目标。使用目录挂载，避免 `subPath` 固定旧文件。
3. 从策略删除旧指纹，验证旧凭据被拒绝，其余服务仍可访问各自的范围。紧急撤销可直接删除对应条目。

业务码 `40101` 表示凭据、有效期或策略无效，`40301` 表示方法或请求超出授权，`50001` 表示同步或运行数据不可用。禁止在失败时自动改用权限更大的凭据。
