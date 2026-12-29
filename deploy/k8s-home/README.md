# KuBuddy 单实例部署

该模板适用于 KuBuddy v0.6.5，包含控制台、服务端和独立的 RPC 服务。先选择测试集群并建立 `kubuddy` 命名空间，准备一个新数据库和专属数据库用户。请勿把环境变量文件加入仓库。

| `kubuddy-install` Secret 中的键 | 说明 |
| --- | --- |
| `DB_DRIVER` | `mysql` 或 `postgresql` |
| `DB_URL` | 例如 `jdbc:mysql://mysql.example:3306/kubuddy` 或 `jdbc:postgresql://pg.example:5432/kubuddy` |
| `DB_USERNAME`、`DB_PASSWORD` | 仅能访问此专用库的用户凭据 |
| `KUBUDDY_ADMIN_DEFAULT_PASSWORD` | 仅首次启动需要，使用随机强密码，最多 72 字节。确认登录后从 Secret 移除 |

将上述键写入仅自己可读的 `install.env`。使用目标环境的凭据管理工具准备此文件。可按需添加 `NACOS_ADDR`、`NACOS_NAMESPACE_ID`、`NACOS_GROUP`、`NACOS_USERNAME`、`NACOS_PASSWORD` 和 `KUBUDDY_CACHE_*`。

```sh
kubectl -n kubuddy create secret generic kubuddy-install --from-env-file=install.env
# 在 ku-service 仓库根目录运行。DIGEST 使用已校验的多架构镜像摘要。
./scripts/render-deploy-manifest.sh v0.6.5 "$DIGEST" kubuddy.yaml
kubectl apply -f kubuddy.yaml
kubectl -n kubuddy rollout status deployment/ku-service
kubectl -n kubuddy port-forward service/kubuddy 9090:80 19095:19095
```

打开 `http://127.0.0.1:9090/`，检查 `http://127.0.0.1:19095/readyz`。如需对外提供服务，在受信入口终止 TLS，并限制日志流与 RPC 端口到明确的客户端。使用持久化 Helm 缓存时请为 `HELM_STATE_DIR` 单独挂载可写目录。

Fuxi 等服务通过 `kubuddy-rpc.kubuddy.svc:9091` 访问。观察授权默认关闭。服务端读取可选 Secret `kubuddy-deployment-observer` 的 `policy.json`，客户端分别挂载独立的 `client.json`。详见 [观察授权](https://github.com/tuxbuddy/ku-service/blob/main/docs/deployment-observer.md)。请勿给服务端 Pod 配置集群管理员权限。新实例通过控制台登记所需集群。

## 工作负载名称

本版 Deployment、容器和选择器使用 `ku-service`。命名空间为 `kubuddy`。已有 KuBuddy 实例切换前应先核对当前 Deployment、Service 和监控选择器，安排停机或就绪切换，避免两个工作负载同时使用同一数据库。Nacos 的默认 HTTP 注册名为 `ku-service`，自定义名称可通过 `NACOS_SERVICE_NAME` 设置。RPC 注册名仍为 `kubuddy-rpc`。
