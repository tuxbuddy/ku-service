# Changelog

## [v0.6.3] - 2026-12-29

### ReplicaSet 缓存

- 发现 `apps/v1` 的 ReplicaSet 后，全量同步会为它建立独立任务，后续增量同步会更新副本状态并归档已删除的对象。缓存保留 UID、控制器引用和修订号，便于核对 Deployment、ReplicaSet 和 Pod 的归属。
- 查询仍沿用原有权限。集群连接身份缺少列举 ReplicaSet 的权限时，先检查任务状态，再判断版本历史是否为空。用户只获准查看 Deployment 时不能据此列出 ReplicaSet。

### 安装与核验

- 镜像 `ghcr.io/tuxbuddy/ku-service:v0.6.3` 支持 Linux amd64 和 arm64，包含[同版本控制台](https://github.com/tuxbuddy/ku-frontend/releases/tag/v0.6.3)。安装请按[部署说明](https://github.com/tuxbuddy/ku-service/tree/v0.6.3/deploy/k8s-home)核对镜像摘要。
- 从 v0.6.2 升级无需迁移数据库。首次同步完成后，检查 `apps/replicasets` 全量状态、增量计数和访问范围。共享计划开关与观察策略均保持现有配置。

## [v0.6.2] - 2026-12-28

### 权限与控制台

- [服务端 #152](https://github.com/tuxbuddy/ku-service/pull/152) 在查询当前和已删除资源时，先按用户的集群与命名空间权限过滤，再计算总数和分页。没有相应列表权限时返回空列表。
- [同版控制台](https://github.com/tuxbuddy/ku-frontend/releases/tag/v0.6.2) 在会话失效或资源身份变化时清除旧详情，丢弃过期响应。请配套升级、清理代理缓存并重新登录。

### 安装和接入

- Linux AMD64 和 ARM64 镜像为 `ghcr.io/tuxbuddy/ku-service:v0.6.2`，内置同版控制台。部署时核对镜像摘要。下载独立程序时，请使用 `ku-checksums.txt` 校验，并参考[安装说明](https://github.com/tuxbuddy/ku-service/tree/v0.6.2/deploy/k8s-home)。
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
