# Changelog

## [v0.6.1] - 2026-12-27

### 发布与部署

- 源码与 Go 模块统一使用 `github.com/tuxbuddy/ku-service`。从 `ghcr.io/tuxbuddy/ku-service:v0.6.1` 拉取 Linux AMD64 或 ARM64 镜像，其中已包含[同版控制台](https://github.com/tuxbuddy/ku-frontend/releases/tag/v0.6.1)。
- 独立程序以 `ku-` 开头，提供 `ku-checksums.txt` 和 `build-manifest.json`。镜像部署请参阅[安装说明](https://github.com/tuxbuddy/ku-service/tree/v0.6.1/deploy/k8s-home)。
- Kubernetes 模板使用 `ku-service` 作为工作负载名称，Nacos 的默认 HTTP 服务名同为 `ku-service`。切换已有实例时请核对服务发现和选择器，避免两个工作负载同时读写同一数据库。RPC 仍使用 `kubuddy-rpc`。

### 数据与接入

- 本次未改变 KuBuddy 的数据库结构版本。全新安装需独立空库并设置 `KUBUDDY_ADMIN_DEFAULT_PASSWORD`。已初始化的实例只校验版本和结构。旧产品数据库不支持原地升级。
- 登录、回调、权限组及资源接口使用 `*.kubuddy.cn`。服务调用方改用 [Go SDK v0.10.1](https://github.com/tuxbuddy/ku-sdk/releases/tag/go/v0.10.1)，为观察凭据明确授权 `deployments` 及所需资源。
