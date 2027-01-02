# KuBuddy 服务端

KuBuddy 使用 Go、Hertz 和 Kitex 提供 Kubernetes 管理控制台、受控变更计划和只读观察接口。

[安装指南](https://tuxbuddy.github.io/kubuddy/) · [控制台](https://github.com/tuxbuddy/kubuddy-frontend) · [Go SDK](https://github.com/tuxbuddy/kubuddy-sdk/tree/main/go) · [下载](https://github.com/tuxbuddy/kubuddy-service/releases/latest)

[集群运维、Agent 审批与迁移配置](docs/cluster-operations.md) 适用于当前源码与配套控制台。

## 安装 v0.10.1

> v0.6.6 已恢复 `kubuddy-service` 仓名、镜像名和默认 HTTP 注册名。已部署 `ku-service` 的用户请先阅读[兼容与回切](deploy/k8s-home/README.md#旧实例原位升级)。

> 自 0.6.5 起支持[按连接设置缓存范围](docs/cluster-sync-scopes.md)。仅需实时操作的连接可以关闭缓存，其他连接可以指定需要同步的资源。[升级说明](docs/releases/v0.10.1.md) · [此前版本的安装与回切记录](docs/installation-check.md)

**首次安装需要独立的空 MySQL 或 PostgreSQL 数据库。** 从 v0.6.6 原位升级请保留现有库。首次从其他产品迁入时请保留原库并另建环境。首次启动会在数据库锁内建表并创建 `admin` 用户。此后启动只校验数据库版本和表结构，遇到不受支持或不完整的数据库会停止。`-skip-ddl` 同样要求结构校验通过。请重新登记集群、回调地址、用户组、权限和机器凭据。

推荐使用 [Kubernetes 安装模板](deploy/k8s-home/README.md)。`ghcr.io/tuxbuddy/kubuddy-service:v0.10.1` 包含同版本的控制台，支持 Linux amd64 和 arm64。部署时使用已验证的镜像摘要。不要用其他卷覆盖镜像内的 `/app/public`。

如需本地构建，安装 [go.mod](go.mod) 指定的 Go 工具链。先用本地凭据管理器提供 `DB_USERNAME`、`DB_PASSWORD` 和首次启动所需的 `KUBUDDY_ADMIN_DEFAULT_PASSWORD`。管理员初始密码需非空且不超过 72 字节，确认能登录后可移除该环境变量。

```sh
export DB_DRIVER=mysql
export DB_URL='jdbc:mysql://127.0.0.1:3306/kubuddy'
# 若需要控制台，在干净的源码目录中下载并验证对应版本的静态文件。
./scripts/fetch-console.sh v0.10.1
make build
./bin/kubuddy -config etc/config.yaml
```

使用 PostgreSQL 时设置 `DB_DRIVER=postgresql`，例如 `DB_URL=jdbc:postgresql://127.0.0.1:5432/kubuddy`。完整键名见 [配置示例](etc/config.yaml)。不要将口令提交到源码或 Nacos。

| 端口 | 用途 |
| --- | --- |
| 8080 | 控制台、HTTP API 与统一运维接口 `/healthz`、`/readyz`、`/version`、`/status`、`/metrics` |
| 9090 | 内部 Kitex 服务 `kubuddy-rpc` |
| 19095 | 日志流、终端与事件流 |

仅将必要的端点通过受信 TLS 入口提供给对应客户端。启动后检查 `curl -fsS http://127.0.0.1:8080/readyz`，再访问 `http://127.0.0.1:8080/`。管理员重置账号密码时必须输入新密码，个人改密和管理重置均只通过 JSON 请求体传递。

## 接入服务

```sh
go get github.com/tuxbuddy/kubuddy-sdk/go@v0.11.0
```

只需要读取指定工作负载时，按[观察授权](docs/deployment-observer.md)签发专属凭据。单项授权也要放入数组并明确列出 `deployments`。读取资源树或事件时，始终核对集群身份、Deployment UID 和数据时效。变更计划使用独立执行身份并保留审批步骤。

- [集群读取与受控变更的接入说明](https://github.com/tuxbuddy/kubuddy-sdk/blob/main/go/SERVICE_INTEGRATION.md)
- [运行与观测](docs/operations.md)涵盖 Nacos、Kitex、审计、指标及超时设置。
- [MCP 工具清单](docs/mcp-tools.json)描述工具的风险、审批和输入结构。运行时以调用者可见的工具为准。

## 开发与验证

```sh
make check
bash tools/gen.sh --check
./scripts/release-smoke.sh
```

路由变更遵循[接口维护流程](docs/IMPLEMENTING_A_ROUTE.md)。维护数据库时同步更新两种方言，参考 [DDL 规范](pkg/ddl/AGENTS.md)。可运行 `./scripts/test-db-isolated.sh` 自动创建并清理两个仅绑定本机的临时数据库，或使用两个专用测试库验证 `make test-db`，显式提供 `KB_TEST_DB`、`KB_TEST_USER`、`KB_TEST_PASS` 和对应端口 `KB_TEST_MYSQL_PORT`、`KB_TEST_PG_PORT`。不要指向业务库。

[镜像发布](docs/release-image.md) · [变更记录](CHANGELOG.md)

## License

本项目采用 [MIT](LICENSE) 许可证。
