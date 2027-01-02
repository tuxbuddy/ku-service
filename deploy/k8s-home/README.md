# KuBuddy 单实例部署

该模板适用于 KuBuddy v0.11.0，包含服务端和独立的 RPC 服务。先选择测试集群并建立 `kubuddy` 命名空间，准备一个新数据库和专属数据库用户。请勿把环境变量文件加入仓库。

| `kubuddy-install` Secret 中的键 | 说明 |
| --- | --- |
| `DB_DRIVER` | `mysql` 或 `postgresql` |
| `DB_URL` | 例如 `jdbc:mysql://mysql.example:3306/kubuddy` 或 `jdbc:postgresql://pg.example:5432/kubuddy` |
| `DB_USERNAME`、`DB_PASSWORD` | 仅能访问此专用库的用户凭据 |
| `KUBUDDY_ADMIN_DEFAULT_PASSWORD` | 仅首次启动需要，使用随机强密码，最多 72 字节。确认登录后从 Secret 移除 |

将上述键写入仅自己可读的 `install.env`。使用目标环境的凭据管理工具准备此文件。可按需添加 `NACOS_ADDR`、`NACOS_NAMESPACE_ID`、`NACOS_GROUP`、`NACOS_USERNAME`、`NACOS_PASSWORD` 和 `KUBUDDY_CACHE_*`。

```sh
kubectl -n kubuddy create secret generic kubuddy-install --from-env-file=install.env
# 在 kubuddy-service 仓库根目录运行。DIGEST 使用已校验的多架构镜像摘要。
./scripts/render-deploy-manifest.sh v0.11.0 "$DIGEST" kubuddy.yaml
kubectl apply -f kubuddy.yaml
kubectl -n kubuddy rollout status deployment/kubuddy-service
kubectl -n kubuddy port-forward service/kubuddy 8080:8080 19095:19095
```

检查 `http://127.0.0.1:8080/readyz` 和 `/version`。网页由[前端 Deployment](https://github.com/tuxbuddy/kubuddy-frontend/blob/v0.11.0/scripts/deploy/README.md) 独立提供。如需对外提供服务，在受信入口终止 TLS，并限制日志流与 RPC 端口到明确的客户端。使用持久化 Helm 缓存时请为 `HELM_STATE_DIR` 单独挂载可写目录。

Fuxi 等服务通过 `kubuddy-rpc.kubuddy.svc:9090` 访问。观察授权默认关闭。服务端读取可选 Secret `kubuddy-deployment-observer` 的 `policy.json`，客户端分别挂载独立的 `client.json`。详见 [观察授权](https://github.com/tuxbuddy/kubuddy-service/blob/main/docs/deployment-observer.md)。请勿给服务端 Pod 配置集群管理员权限。新实例通过控制台登记所需集群。

## 工作负载名称

本版 Deployment、容器和选择器使用 `kubuddy-service`。命名空间为 `kubuddy`。已有 KuBuddy 实例切换前应先核对当前 Deployment、Service 和监控选择器，安排停机或就绪切换，避免两个工作负载同时使用同一数据库。Nacos 的默认 HTTP 注册名为 `kubuddy-service`，自定义名称可通过 `NACOS_SERVICE_NAME` 设置。RPC 注册名仍为 `kubuddy-rpc`。

## 旧实例原位升级

从 `ku-service` 升级时请保留原 Deployment、容器名、Pod 标签、Service 和监控选择器。先保存原清单、镜像摘要、配置及可恢复的数据副本。若原来使用默认的 Nacos HTTP 名称，请在现有环境中显式设置 `NACOS_SERVICE_NAME=ku-service`。已有自定义值原样保留。未启用 Nacos 时无需设置。RPC、回调地址、API 组、Secret 和数据库版本均不变。

对于使用原标准模板的实例，可渲染兼容清单并先检查差异。存在额外挂载、环境变量或策略时，请在自己的清单上仅更新镜像及必要的注册名。不要在同一库旁再创建一个 Deployment，也不要用新安装的监控模板覆盖旧选择器。

```sh
KUBUDDY_LEGACY_NAMES=1 ./scripts/render-deploy-manifest.sh v0.11.0 "$DIGEST" upgrade.yaml
kubectl diff -f upgrade.yaml
```

仅在确认原有标签、端口、凭据、配置、观察策略和存储均保留后切换。验证 `/readyz`、控制台登录、受限账号列表和 RPC 观察。回切时恢复保存的清单、原镜像摘要和静态目录。遇到不受支持的数据库结构请停止，切勿手工修改版本标记。

## 等待服务发现缓存过期

使用 Nacos 且消费端会缓存地址时，可在工作负载中设置 `KUBUDDY_NACOS_DRAIN`，或在本地配置中填写 `nacos.drain`。环境变量优先，取值为 0 到 2 分钟的时长，默认 `0s`。没有启用 Nacos 或未成功注册时跳过等待。服务端在两个监听就绪后注册，在结束信号到达后交还后台任务租约、注销地址、继续处理旧地址上的请求，最后关闭监听。注册中心发生故障时仍应核对实际摘除结果。

等待时间需覆盖消费端的地址缓存、负载均衡刷新周期和传播耗时。例如缓存 30 秒、刷新周期 5 秒时，可从 `40s` 开始验证。此时可将 `terminationGracePeriodSeconds` 设为 90，给后台任务退出、注销和连接收尾留出时间。请结合实际运行耗时调整。单独在 `preStop` 中等待会推迟注销。

先检查副本可短时共存、租约只有一个持有者、新副本可接收 HTTP 和 RPC 调用。预演升级，保留旧镜像摘要、环境变量和终止宽限期。第一次更新替换的是旧版进程，需再滚动一次已开启此功能的版本。观察注册表先移除旧地址，验证等待期内访问旧地址仍有响应、结束后旧进程正常退出，检查调用方连接错误和重试。回退时让当前进程完整退出，并恢复原镜像、等待配置和终止宽限期。
