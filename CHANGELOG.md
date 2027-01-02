# Changelog

## [v0.11.0] - 2027-01-02

### 套件与集群运维

- **部署方式变更**　服务端镜像仅提供后端。请单独部署 [KuBuddy 控制台 v0.11.0](https://github.com/tuxbuddy/kubuddy-frontend/releases/tag/v0.11.0)，通过同源入口分发页面与 API。旧版外部静态目录需要显式设置 `STATIC_LOCATIONS`。
- 控制台支持套件市场、六类资源扩展和监控安装向导。
- 兼容旧版服务代理注解与监控采集器。代理票据绑定登录用户及服务目标，新增隔离视图、空闲过期、活动续签和会话统计。
- 新增 Pod 目录与文件操作，修正 Helm 安装和升级使用的目标命名空间，补充同步任务、资源历史与权限校验。

### Agent、MCP 与迁移

- 新增审批策略、影子模式、规则试算、变更集、影响分析、延期和治理统计。未配置策略时沿用人工审批。
- MCP 认证事件流支持心跳与资源变化通知，列表工具增加输出模式和分页能力。
- 新增 v3 清单读取、集群检查、权限映射、迁移预览、分阶段执行与脱敏报告。旧登录凭据不会随清单复制。

升级前请备份配置和数据库。独立部署需同步更新控制台，反向代理应保留服务视图的安全响应头。使用内网 v3 来源时配置 `KUBUDDY_V3_ORIGINS`。详见[配置与升级说明](https://github.com/tuxbuddy/kubuddy-service/blob/v0.11.0/docs/cluster-operations.md)。

## [v0.10.1] - 2027-01-02

### 观察凭据修复

- 观察凭据的按名实时 Deployment 读取改为带 `fieldSelector=metadata.name` 的 list 查询，仍直接查询 apiserver、不读同步缓存。修复集群导入身份只有 `list deployments` 权限时（如 Studio 的 studio-30）`GetLiveDeployment` 返回 50001 的问题。ConfigMap 仍为按名单对象的 GET。
- 翻页、UID 去重、跨页 `resourceVersion` 一致性、名称/命名空间/UID/`resourceVersion` 校验与字段脱敏规则不变。

从 v0.10.0 升级不涉及数据库结构、工作负载名、端口或客户端协议变更。

## [v0.10.0] - 2027-01-02

### 观察凭据：按名白名单实时读取

- 观察凭据策略新增可选 `configMaps` 名称白名单（1 到 32 个合法 DNS 子域名，不得重复）。`resources` 必须同时包含 `configmaps`；两者不一致、名字非法或重复时整份策略拒绝（#174）。
- 新增按名实时读取（直接 GET apiserver，不读同步缓存，也不回退缓存）：`resource=configmaps` 只允许白名单内的 ConfigMap，返回 `metadata.name/namespace/uid/resourceVersion` 与 `data` 原样；`resource=deployments` 携带 `name`（须为 `targets` 中登记的目标）返回 `metadata.uid/resourceVersion/generation`、`spec.replicas/paused`、目标容器镜像、`imagePullSecrets` 名称与 `status`（`observedGeneration`、`readyReplicas` 等）。
- 两项只接受单条分页（`pageNum/pageSize` 均为 1，无过滤排序参数）；未授权的名字或参数不符在访问 apiserver 前返回 Forbidden。响应核对名称、命名空间、UID 与 `resourceVersion`，拒绝重定向、非 200 及超大响应。
- 配合 Go SDK [go/v0.11.0](https://github.com/tuxbuddy/kubuddy-sdk/releases/tag/go/v0.11.0) 的 `GetConfigMap` 与 `GetLiveDeployment`。未声明 `configmaps` 的旧观察策略不受影响。
- 补充 MIT `LICENSE` 与 README 许可证节（#156）。

从 v0.9.0 升级不涉及数据库结构、工作负载名、端口或客户端协议变更。

## [v0.9.0] - 2027-01-01

### 配置规范化

- `kubuddy.cluster_sync_scopes` 改为原生 YAML 映射（集群 UID → `live` 或资源列表），不再接受环境变量 `KUBUDDY_CLUSTER_SYNC_SCOPES` 或内嵌 JSON 字符串。JSON 字符串、标量非 `live`、null、重复 UID、非字符串资源等非法写法启动即拒载。
- 配置文件（`-config` 指定的 YAML）与 Nacos dataId 均支持该映射；Nacos 托管面同步改为原生 YAML 结构。
- 从 v0.8.0 升级需要把已有的 `cluster_sync_scopes` / `KUBUDDY_CLUSTER_SYNC_SCOPES` 改写为 YAML 映射并移除旧环境变量。

## [v0.8.0] - 2027-01-01

### 接口与部署规范化

- HTTP 主端口统一为 8080，Kitex RPC 端口统一为 9090（原 9090 / 9091）。
- 新增统一运维接口 `GET /healthz`、`GET /readyz`、`GET /version`、`GET /status`，与 `GET /metrics` 一起在 HTTP 8080 提供，统一使用 `{code,data,message,trace_id}` 信封。
- 删除主端口 `/ping` 脚手架路由，以及 19095 端口上的 `/healthz`、`/readyz`、`/metrics`。19095 只承载日志流、终端和事件流。
- 部署清单的启动、存活和就绪探针改到 HTTP 8080，Nacos 模板与运维文档同步更新。
- 从 v0.7.0 升级需要同步调整 Service 端口、探针端口与 Prometheus 抓取端口。控制台 v0.8.0 与服务端同步发布，控制台代码不变。

## [v0.7.0] - 2027-01-01

### 配置中心与依赖

- Nacos 配置中心支持托管全量非敏感配置：分节结构与 `etc/config.yaml` 一致（`server` / `log` / `database` / `cache` / `outbound` / `otel` / `kubuddy` / `helm` / `auth`），并兼容旧版 `deploy/nacos` 模板的扁平键；同一字段同时出现时新分节优先（#173）。
- 启动时整份应用远端配置；运行期间可热更日志级别、访问日志、机器凭据开关、数据库连接池上限和 Helm 状态目录。
- Nacos 仍只承载非敏感字段。数据库账号口令、Redis 口令、Nacos 凭据与首次管理员口令继续由本地配置或环境变量提供。
- 支持 `kubuddy.cluster_sync_scopes` 配置项。
- OeKit 全部已接入根模块升级到站点最新版本，Nacos 模板与运行文档同步更新（#173）。
- 镜像内置控制台 v0.7.0：控制台代码不变，版本号与服务端同步。

从 v0.6.9 升级不涉及数据库结构、工作负载名、端口或客户端协议变更。

## [v0.6.9] - 2026-12-31

### 修复

- 多副本权限缓存：新增 RBAC 相关表变更监听 worker，任一实例授权、撤权、禁用用户或删除用户后，其它副本约 0.5 秒内失效本实例权限与菜单缓存（#168）。
- 配置快照导入：`KubuddyConfigSnapshotSystemConfig.data` 改为可承载任意 JSON 的结构，修复含 `systemConfigs` 的快照导入/差异预检返回 400 Failed to read request（#169）。
- 镜像内置控制台 v0.6.9：控制台代码不变，版本号与服务端同步。

从 v0.6.8 升级不涉及数据库结构、工作负载名、端口或客户端协议变更。

## [v0.6.8] - 2026-12-31

### 修复

- 配置备份导出：`keySecrets` 段不再查询不存在的 `deleted` 列，修复默认全段导出返回 500「读取 API Key 失败」（#165）。
- 多副本部署：新增系统配置变更监听 worker，任一实例更新 `kb_system_config` 后，其它副本约 2 秒内失效本实例配置、菜单、OIDC 与 JWT 缓存（#166）。
- 镜像内置控制台 v0.6.8：kubeconfig 导入透传 token（#136），系统设置保存携带 `metadata.name`（#137）。

从 v0.6.7 升级不涉及数据库结构、工作负载名、端口或客户端协议变更。

## [v0.6.7] - 2026-12-30

### 滚动升级时保留旧连接

- 使用 Nacos 的实例可以配置 `KUBUDDY_NACOS_DRAIN`。收到结束信号后，实例先从注册中心注销，在等待期内继续接收发往旧地址的 HTTP 和 RPC 请求。默认等待时间为零。
- 开启等待时，HTTP 和 RPC 监听都就绪后才向注册中心发布地址。工作进程仍先停止后台任务并交还调度租约。
- [升级与回退](../../deploy/k8s-home/README.md#等待服务发现缓存过期) 需同时核对 Pod 终止宽限期。第一次升级时，正在退出的旧版进程仍按原行为停机。
- 镜像内置 [控制台 v0.6.7](https://github.com/tuxbuddy/kubuddy-frontend/releases/tag/v0.6.7)。从 v0.6.6 升级不涉及数据库结构、服务名、端口或客户端协议变更。

## [v0.6.6] - 2026-12-29

### KuBuddy 命名与升级

- 服务端模块恢复为 `github.com/tuxbuddy/kubuddy-service`。镜像 `ghcr.io/tuxbuddy/kubuddy-service:v0.6.6` 内置 [同版控制台](https://github.com/tuxbuddy/kubuddy-frontend/releases/tag/v0.6.6)。
- 镜像统一使用 `ghcr.io/tuxbuddy/kubuddy-service`。旧镜像路径不提供重定向。v0.6.2、v0.6.3、v0.6.5 和 v0.6.6 的标签和摘要保持不变。切换和回退时都请使用新地址，记得更新部署、镜像缓存及回退脚本。
- 二进制使用 `kubuddy-*`，旧脚本仍可下载 `ku-*`。用对应前缀的校验文件核对，两个名称的内容相同。容器内可执行 `kubuddy` 或 `ku`。
- 新部署的工作负载和 Nacos HTTP 默认名为 `kubuddy-service`。旧部署请[保留原选择器和注册名](https://github.com/tuxbuddy/kubuddy-service/blob/v0.6.6/deploy/k8s-home/README.md#旧实例原位升级)，回切时恢复原镜像摘要和配置。RPC 仍为 `kubuddy-rpc`，不修改数据库结构、存量品牌配置或凭据。
- 原 Go 客户端可固定在 `github.com/tuxbuddy/ku-sdk/go@v0.10.1`。迁移请更新所有导入并使用 `github.com/tuxbuddy/kubuddy-sdk/go@v0.10.2`。

## [v0.6.5] - 2026-12-29

### 按连接设置缓存范围

- `KUBUDDY_CLUSTER_SYNC_SCOPES` 按集群连接 UID 指定缓存资源。仅实时访问的连接不再创建同步任务。未配置的连接沿用自动发现。
- 选定的资源缺失或返回权限错误时，导入和管理任务都会报告失败。诊断页重试会校验重启同步权限并重新排队异常任务。
- [控制台 v0.6.5](https://github.com/tuxbuddy/ku-frontend/releases/tag/v0.6.5) 展示同步范围、连接健康和仅实时访问状态。Go SDK 仍为 v0.10.1。

### 升级与验证

- 升级前阅读[同步范围说明](https://github.com/tuxbuddy/ku-service/blob/v0.6.5/docs/cluster-sync-scopes.md)，保留可恢复的数据库副本、原配置及镜像摘要。此改动不增加数据库表或列。切换策略时先停止旧同步进程，所有副本使用相同配置。
- 对照集群详情、资源任务和独立的连接健康检查验收。仅实时访问的连接应返回 `importStatus=live` 和空的任务列表，保留已有实时操作权限。
- 镜像 `ghcr.io/tuxbuddy/kubuddy-service:v0.6.5` 包含同版本控制台。二进制部署请另行下载并校验对应控制台压缩包。

## [v0.6.3] - 2026-12-29

### ReplicaSet 缓存

- 发现 `apps/v1` 的 ReplicaSet 后，全量同步会为它建立独立任务，后续增量同步会更新副本状态并归档已删除的对象。缓存保留 UID、控制器引用和修订号，便于核对 Deployment、ReplicaSet 和 Pod 的归属。
- 查询仍沿用原有权限。集群连接身份缺少列举 ReplicaSet 的权限时，先检查任务状态，再判断版本历史是否为空。用户只获准查看 Deployment 时不能据此列出 ReplicaSet。

### 安装与核验

- 镜像 `ghcr.io/tuxbuddy/kubuddy-service:v0.6.3` 支持 Linux amd64 和 arm64，包含[同版本控制台](https://github.com/tuxbuddy/ku-frontend/releases/tag/v0.6.3)。安装请按[部署说明](https://github.com/tuxbuddy/ku-service/tree/v0.6.3/deploy/k8s-home)核对镜像摘要。
- 从 v0.6.2 升级无需迁移数据库。首次同步完成后，检查 `apps/replicasets` 全量状态、增量计数和访问范围。共享计划开关与观察策略均保持现有配置。

## [v0.6.2] - 2026-12-28

### 权限与控制台

- [服务端 #152](https://github.com/tuxbuddy/ku-service/pull/152) 在查询当前和已删除资源时，先按用户的集群与命名空间权限过滤，再计算总数和分页。没有相应列表权限时返回空列表。
- [同版控制台](https://github.com/tuxbuddy/ku-frontend/releases/tag/v0.6.2) 在会话失效或资源身份变化时清除旧详情，丢弃过期响应。请配套升级、清理代理缓存并重新登录。

### 安装和接入

- Linux AMD64 和 ARM64 镜像为 `ghcr.io/tuxbuddy/kubuddy-service:v0.6.2`，内置同版控制台。部署时核对镜像摘要。下载独立程序时，请使用 `ku-checksums.txt` 校验，并参考[安装说明](https://github.com/tuxbuddy/ku-service/tree/v0.6.2/deploy/k8s-home)。
- 数据库结构版本不变。新装请使用独立空库，首次启动设置 `KUBUDDY_ADMIN_DEFAULT_PASSWORD`。结构不匹配时启动会停止，请保留原实例和原库。旧 Kuboard 数据库不支持原地升级。
- 继续使用 [Go SDK v0.10.1](https://github.com/tuxbuddy/ku-sdk/releases/tag/go/v0.10.1)。开放共享访问前，请以受限账号核对资源列表、详情、撤权和重新登录。

## [v0.6.1] - 2026-12-27

### 发布与部署

- 源码与 Go 模块统一使用 `github.com/tuxbuddy/ku-service`。当时的 `ghcr.io/tuxbuddy/ku-service:v0.6.1` 提供 Linux AMD64 或 ARM64 镜像，其中已包含[同版控制台](https://github.com/tuxbuddy/ku-frontend/commit/75eb58817b550ca8c102aac25b85adc54c26fa2d)。
- 独立程序以 `ku-` 开头，提供 `ku-checksums.txt` 和 `build-manifest.json`。镜像部署请参阅[安装说明](https://github.com/tuxbuddy/ku-service/tree/bff2fa10f3f9571ea06f5075d4b9657e3b13113e/deploy/k8s-home)。
- Kubernetes 模板使用 `ku-service` 作为工作负载名称，Nacos 的默认 HTTP 服务名同为 `ku-service`。切换已有实例时请核对服务发现和选择器，避免两个工作负载同时读写同一数据库。RPC 仍使用 `kubuddy-rpc`。

### 数据与接入

- 本次未改变 KuBuddy 的数据库结构版本。全新安装需独立空库并设置 `KUBUDDY_ADMIN_DEFAULT_PASSWORD`。已初始化的实例只校验版本和结构。旧产品数据库不支持原地升级。
- 登录、回调、权限组及资源接口使用 `*.kubuddy.cn`。服务调用方改用 [Go SDK v0.10.1](https://github.com/tuxbuddy/ku-sdk/releases/tag/go/v0.10.1)，为观察凭据明确授权 `deployments` 及所需资源。
