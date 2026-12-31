# KuBuddy 运行与观测

## 列表排序与平台增量拉取语义

**服务端保证**：所有列表排序都追加**唯一 tiebreaker**（主键 `id`）⇒ 列表是**全序**
（同时间戳记录的相对次序确定）。

| 列表 | ORDER BY |
|---|---|
| 变更计划列表 `GET /api/mcp.kubuddy.cn/v4/change-plans` | `create_time DESC, id ASC` |
| 审计事件列表 `GET /api/audit.kubuddy.cn/v4/audit-event` | `req_time DESC, id ASC`（白名单排序时 `<列> <方向>, id ASC`） |
| 审计修订历史 / 会话汇总 | `req_time DESC, id ASC` / `end_time DESC, session_id ASC` |
| 集群同步任务日志 | `create_time DESC, id ASC` |

**平台侧增量拉取协议**（不漏不重）：

1. 记下上次拉到的**最新一行**作为水位 `(create_time, id)`；
2. 本次从第 1 页往后翻，**遇到水位行即停** ⇒ 停线以上就是本轮增量；
3. 同一 `id` 只认第一次 ⇒ 翻页途中并发写入造成的重复被吃掉。

**为什么不给 REST 加游标参数**：主端口的路径/参数集合是**对拍契约面**（§7.2 首段），
819 例黄金对拍在外部环境跑（本仓无对拍执行器）⇒ 无法在本轮核验新增参数是否破坏契约面；
issue #25 的判据允许「游标翻页接口**或**语义声明」⇒ 本轮走语义声明路线，
**对外参数、响应结构、`pageNum/pageSize` 默认值（1/10）与 `pageSize ≤ 100` 校验全部不变**。

完整契约与边界见 `docs/paging-semantics.md`。

### 审计对外查询接口

审计事件表**按月分表**（`kb_audit_event_<yyyyMM>`）⇒ 平台按单一表名同步会随月份切换而失效。
平台侧专用接口 `GET /audit/events`（**19095 独立端口**，不在 819 例对拍矩阵内）把物理分表
收进服务端：时间范围 + **游标翻页**返回事件，**平台不需要知道表名、不需要知道表何时存在**；
每条事件带**跨月唯一**的 `eventId`（UUID），平台按它幂等入库。

- 端点：`GET http://<host>:19095/audit/events?startTime=...&endTime=...&limit=100&cursor=...`
- 鉴权：`Bearer <JWT>` 或 `Bearer <AK>.<SK>`（后者需 `AUTH_ACCEPT_ACCESS_KEY=1`）+ 审计读权限
- 主端口的审计列表 `GET /api/audit.kubuddy.cn/v4/audit-event` 使用同一认证与授权策略
- 分表生命周期（月表创建时机 / 跨月写入落哪张表 / 保留期）与游标契约见
  `docs/audit-table-lifecycle.md`

## MCP 机器可读工具清单

平台的「MCP 网关 / 工具注册中心」路线要能**不建立 MCP 会话**就枚举工具面，而运行时的
`tools/list` 是**逐用户裁剪**的（白名单 → RBAC → capability 门 → 审批门，四道）⇒ 没有一份
稳定、机器可读、可按 tag 取的全量清单面。

`docs/mcp-tools.json` 就是这份清单：

- **单一真相**：由 `pkg/mcp/manifest.go` 从**运行时注册表**（`mcp.Tools` + `mcp.PlanOnlyTools`）
  直接构造 ⇒ 每个工具的 `name` / `description` / `inputSchema` 与 `tools/list` **逐字段一致**
  （不是手抄的第二份清单）。
- **逐工具标注**（全部可推导，零手抄表）：

  | 字段 | 含义 | 来源 |
  |---|---|---|
  | `annotations.readOnlyHint` | 是否只读 | 非写工具为 true |
  | `kubuddy.kind` | `read` / `write` | `mcp.Tool.PlanOnly`（本仓对「写工具集合」的定义） |
  | `kubuddy.requiresApproval` | 是否必须经 plan 审批流 | 同上 |
  | `kubuddy.dangerLevel` | `LOW`/`MEDIUM`/`HIGH` | `mcp.ToolMeta.DangerLevel` |
  | `kubuddy.dryRunSupported` | 是否支持 dryRun 预演 | `mcp.ToolMeta.DryRunSupported` |
  | `kubuddy.visibility.*` | 可见性条件（scope/apiGroup/resource/verb/skipRbac） | `mcp.ToolMeta` |
  | `kubuddy.visibility.capabilityFeatureKey` | capability 门判定键 | `mcp.CapabilityFeatureKey`（与运行时门同源） |

- **官方 schema 形态**：`tools[]` + `inputSchema`（JSON Schema）⇒ 通用 MCP 客户端/网关可直接消费。
- **按 tag 取**：`https://raw.githubusercontent.com/tuxbuddy/kubuddy-service/<tag>/docs/mcp-tools.json`
- **CI 门禁**：改了工具没重生成清单 ⇒ `pkg/mcp` 的 `TestManifestMatchesCommittedFile` 判红
  （入库文件与现算结果按**字节**比对；跑在 `make test` ⇒ CI 门禁）。
  重生成：`make mcp-manifest`（等价于 `go run ./tools/mcpmanifest -out docs/mcp-tools.json`）。

⚠ 清单是**全量**注册表（含被审批门藏起的写工具），运行时 `tools/list` 是它的**逐用户子集**；
平台侧按 `kubuddy.visibility` / `requiresApproval` 自己裁剪，而不是靠试调用去探。

## Nacos 服务注册与发现

平台要按**服务名**发现 kubuddy 实例（滚动更新摘除、换址不改配置），此前本仓零注册发现面。

- **接入面**：`github.com/oekit/bootstrap/nacos`（**嵌套模块** ⇒ 根包保持零 Nacos 依赖，
  nacos-sdk-go v2 的 60+ 三方模块被隔离在嵌套模块内）+ `github.com/oekit/registry/nacos`
  的配置类型；接线是 `nacos.WithNNS(cfg, port, nil)` **一个选项**。
- **零副作用**：未配置 `NACOS_ADDR` ⇒ **不挂 NNS 组件** ⇒ 本地开发 / 无 Nacos 环境
  不连 Nacos、不注册、不反注册。
- **时序由组件保证**：注册等就绪门（`app.Ready()`，本仓由 `hertz.WithOnReady` 触发）；
  关停按**注册逆序**释放 ⇒ **nns-deregister → server.Shutdown**（反注册先于 server 关闭）。
- **配置面**（env tag，仓内既有纪律：env > 文件 > 默认）：

  | env | 默认 | 含义 |
  |---|---|---|
  | `NACOS_ADDR` | 空（= 不启用） | Nacos 地址 host:port |
  | `NACOS_NAMESPACE_ID` | `dev` | namespace，**按环境隔离** |
  | `NACOS_SERVICE_NAME` | `kubuddy-service` | 注册到 NNS 的服务名（平台按此名发现） |
  | `NACOS_GROUP` | `DEFAULT_GROUP` | 注册分组 |
  | `NACOS_CONTEXT_PATH` | 空 | 反代 context path（如 `/nacos`） |
  | `NACOS_GRPC_PORT` | 空 | NodePort 形态下的 gRPC 端口覆写 |
  | `NACOS_USERNAME` / `NACOS_PASSWORD` | 空 | 注册中心凭据（**不进日志**） |

- **数据面边界**：`NacosBootstrap()` 只填服务注册参数（DataId 留空）；配置中心走独立的
  `NacosConfigBootstrap()`（带 dataId），见下文「配置接入 Nacos 配置中心」。

## 对内 RPC 面（Kitex）与 rpcx 客户端包

平台的服务间调用纪律是「Kitex + oekit NNS 发现名、禁止 HTTP 直连」⇒ 本仓除
HTTP 面外，另开一个**只读**的 Kitex RPC 面，并随仓提供 `rpcx/` 客户端包
（平台侧消费方引它，先例 fuxi_engine/rpcx、octopus/rpcx）。

- **契约**：`idl/rpc/kubuddy.thrift`（`namespace go kubuddyrpc`，service
  `KubuddyRPCService`）—— 集群列表 / 集群详情 / 资源查询 / 变更计划列表 /
  变更计划详情。**只读面**：写操作（导入/删除集群、审批/回滚计划）不在本契约内。
  生成产物 `kitex_gen/kubuddyrpc/**` 入库。
- **载荷口径**：每个对象既有**类型化常用字段**，也有 `payloadJson`（REST 面原文
  JSON）⇒ 平台按字段消费，也可在契约跟进 REST 演进前先读
  全量载荷。
- **一份实现，两个面**：REST 与 RPC 调**同一套**业务核（`biz/service/rpc_query.go`）
  ⇒ 不会漂移；REST 面的状态码 / 文案 / 字段序逐字不变，由**逐字节相等**的用例钉住。
- **普通机器身份**。RPC metadata `x-kubuddy-access-key` 携带 `AK.SK`，与 REST 共用
  `kb_u_key_secret`。账号须已启用且未过期。密钥或账号无效返回 `40101`。
  在 `kubuddy` 作用域按需授予 `cluster.kubuddy.cn/cluster` 的 `list`（集群列表、
  缓存对象查询）或 `get`（集群详情）。权限不足返回 `40301`。变更计划只允许所属用户读取。
- **部署观察身份**。只需核对指定 Deployment 和 Pod 时，使用[独立观察凭据](docs/deployment-observer.md)。
  授权范围由观察策略限定，无需授予集群级角色。
- **发现**：NNS **分名注册** —— HTTP 端点 `kubuddy-service`、RPC 端点
  `kubuddy-rpc`（NNS 的 Instance 是单端口模型，两个端点各占一个名字）。
  **端口随实例元数据下发 ⇒ 消费方无须写死端口**。

  | env | 默认 | 含义 |
  |---|---|---|
  | `SERVER_RPC_PORT` | `9091` | Kitex RPC 端点监听端口（**不是** 9090） |
  | `NACOS_RPC_SERVICE_NAME` | `kubuddy-rpc` | RPC 端点的 NNS 服务名 |

- ⚠️ **为什么 RPC 不是 9090**：本仓的 HTTP 主端口**就是 9090**（SERVER_PORT 默认值、
  部署清单、探针口径与 **819 例黄金对拍矩阵**全部锚在 9090）⇒ 同进程不能在 9090
  再起第二个 listener ⇒ RPC 落独立端口 9091，主端口路由与对拍契约**零变化**。
- **客户端包** `rpcx/`：`DiscoveryName` + `DefaultFallbackAddr` +
  `WithNNS` / `WithFallbackAddr` / `WithRPCTimeout` / `WithAccessKey` +
  `NewClient`。服务发现经 oekit NNS；直连仅限本地 / port-forward / 联调冒烟。

## 出站 apiserver 的熔断 / 安全重试 / trace 透传

平台要求 kubuddy 的**出站**调用也有统一的服务治理口径。方向上先划清：
**kubuddy → apiserver 是外部集成面**（apiserver 不是注册到 NNS 的服务，是用户导入的集群）
⇒ 登记 mesh 白名单、**不走 NNS**；**平台 → kubuddy** 才走 NNS（见 §12 / §13）。

- **熔断判据（相对原版 Java 的行为变更）**：原版只把传输层 IO 异常记为失败、
  HTTP 非 2xx 一律不熔断；本单按 issue 口径改为「**4xx 不计失败、5xx/网络错误计失败**」。
  - 网络错误 ⇒ 计失败；5xx ⇒ 计失败（**响应原样交回调用方**，不改写成 error ⇒
    调用方的状态码 / 文案 / 语义逐字不变）；4xx ⇒ **既不计失败、也不复位**；
    2xx / 3xx ⇒ 成功复位。
  - ⚠ **偏离声明**：同一集群 5 分钟内连续 3 次 5xx ⇒ 该集群后续请求 fast-fail 5 分钟
    （此前不会）。819 例黄金对拍矩阵是本地/手工台架（不在 CI）⇒ 对拍需在 apiserver
    健康时进行。
- **换实例重试**：只对**只读请求**（GET/HEAD/OPTIONS）重试，写操作
  （POST/PUT/PATCH/DELETE）**不自动重试**（重放会产生重复副作用）。5xx / 429 /
  网络错误触发；重试用尽后**仍把真实响应交回调用方**。「换实例」= 重新建连
  （重试那次不复用旧连接）⇒ apiserver 是多 IP 域名时自然落到另一个实例。
- **trace 透传**：出站请求起 client span 并注入 traceparent（未初始化 tracing 时
  全局 tracer/propagator 是 noop ⇒ 零开销跳过）。链路层序：
  **熔断 → trace → 重试 → 底层传输**（熔断在最外层 ⇒ 熔断按**逻辑调用**计失败，
  重试不放大计数）。
- **连接池与超时可配**（原先写死在 client.go）：

  | env | 默认 | 含义 |
  |---|---|---|
  | `KUBUDDY_OUTBOUND_MAX_IDLE_CONNS_PER_HOST` | `10` | 每 host 最大空闲连接数 |
  | `KUBUDDY_OUTBOUND_MAX_CONNS_PER_HOST` | `0` | 每 host 最大连接数（0 = 不限） |
  | `KUBUDDY_OUTBOUND_IDLE_CONN_TIMEOUT` | `90s` | 空闲连接回收时间 |
  | `KUBUDDY_OUTBOUND_CONNECT_TIMEOUT` | `10s` | 连接建立超时 |
  | `KUBUDDY_OUTBOUND_RETRY_MAX` | `1` | 只读请求额外重试次数（0 = 关闭重试） |
  | `KUBUDDY_OUTBOUND_RETRY_BACKOFF` | `200ms` | 重试退避基数（线性） |

  ⚠ 默认值与改动前**逐字一致**（除新增的重试能力）⇒ 不配 env 时行为零变化。
  ⚠ `0` 是合法值（关重试 / 不限连接数），「未配置」用**负值**表达。

## 配置接入 Nacos 配置中心

平台环境配置统一走 Nacos（dataId 口径 + prod 强校验）。本仓把**全量非敏感配置**
交给配置中心托管：分节结构与 `etc/config.yaml` 一致（server / log / database /
cache / outbound / otel / kubuddy / helm / auth），并兼容旧版 `deploy/nacos` 模板的
扁平键（port / log_level / logstream_port / request_idle / redis）；同一字段同时出现时
新分节优先。**DB 内的业务系统配置**（登录策略、菜单等）**保持现状不动** —— 那是
应用配置（sysconf 从 `kb_system_config` 读）。

- **托管面 = 类型白名单**（`pkg/config/nacos_config.go` 的 `NacosConfig`，旧名
  `InfraOverrides` 保留兼容别名）：`database.user/password`、`cache.redis.password`、
  `nacos.*`、`kubuddy.admin_default_password` 等敏感字段**不在类型里** ⇒ 远端 YAML
  写了也不会被解析（yaml.v3 忽略未知键）⇒ 敏感值不可能从配置中心进入进程。
  Nacos 自身的 bootstrap 地址与凭据只能走本地配置 / env；`mcp.*` 是历史死字段，不再托管。
- **dataId 命名**：`<svc>[-prod].yaml` ⇒ `kubuddy.yaml`（非 prod namespace）/
  `kubuddy-prod.yaml`（prod namespace）；可用 `NACOS_DATA_ID` 显式覆盖。
- **prod 强校验**：prod namespace 下 dataId 必须带 `-prod` 后缀，否则**启动
  fail-fast**（不用 dev dataId 起 prod 实例）。
- **启动期**：远端非敏感配置覆盖本地（env/文件/默认）；连接失败 / 拉取失败 / 解析失败
  ⇒ **保留本地配置**并 WARN，不阻断启动。
- **热更**（Listen 监听变更）：日志级别、访问日志开关、REST 机器凭据开关、DB 连接池
  上限、Helm 状态目录**立即生效**；端口 / DSN / 驱动 / 缓存 / OTel / Swagger /
  同步 TTL 等需重启字段只记 WARN，不改写运行值。
- **模板**：`deploy/nacos/kubuddy.yaml`（dev）、`deploy/nacos/kubuddy-prod.yaml`（prod）。

  | env | 默认 | 含义 |
  |---|---|---|
  | `NACOS_DATA_ID` | 按 namespace 推导 | 配置中心 dataId |
  | `LOG_LEVEL` | （空） | 日志级别（也可由 Nacos 托管） |
  | `LOGSTREAM_PORT` | `19095` | 独立端口（日志流 / exec / SSE / 探针 / metrics） |

## 指标与链路面接入平台可观测口径

平台的可观测口径 = **oekit/metrics**（Prometheus）+ **OTel 链路**（OTLP）。本仓
此前只有 19095 端口上的**手写少量计数**，链路为零。

### 指标面

- 指标注册到 `oekit/metrics` 的**自定义 Registry**（与平台 5 服务同款抓取面）；
  通用收集器（go / process / build_info / start_time）由 `metrics.Init("kubuddy")` 补齐。
- ⚠ **既有指标名逐字保留**（`kubuddy_sse_active_connections` 等 5 个）⇒ 平台既有
  看板 / 告警不破（只是从手写文本迁到正规 Collector）。
- 新增平台口径指标面：

  | 指标 | 类型 | 含义 |
  |---|---|---|
  | `kubuddy_http_requests_total` | counter | 入站请求计数（method/route/status） |
  | `kubuddy_http_request_duration_seconds` | histogram | 入站请求耗时（**分位由此派生**） |
  | `kubuddy_db_pool_connections` | gauge | DB 连接池水位（open/idle/max/wait_count） |
  | `kubuddy_redis_pool_connections` | gauge | Redis 连接池水位（total/idle/wait_count） |
  | `kubuddy_cluster_sync_clusters` | gauge | 集群缓存水位（按健康状态分桶） |
  | `kubuddy_cluster_sync_last_success_timestamp_seconds` | gauge | 集群同步最近成功时间 |
  | `kubuddy_apiserver_requests_total` | counter | 出站 apiserver 调用（cluster/result） |

- ⚠ **抓取面只在 19095 独立端口**（主端口不能新增路径 ⇒ 对拍契约零影响）。
- 抓取配置示例：

  ```yaml
  # kube-prometheus-stack 的 ServiceMonitor（等价物）
  apiVersion: monitoring.coreos.com/v1
  kind: ServiceMonitor
  metadata:
    name: kubuddy
    namespace: monitoring
  spec:
    selector:
      matchLabels:
        app: kubuddy
    endpoints:
      - port: metrics        # ⚠ 19095 独立端口（不是主端口 9090）
        interval: 30s
        path: /metrics
  ```

  ```yaml
  # 原生 Prometheus scrape_config
  scrape_configs:
    - job_name: kubuddy
      scrape_interval: 30s
      static_configs:
        - targets: ['kubuddy.kubuddy.svc.cluster.local:19095']
  ```

### 链路面

- ⚠ **默认不启用**：未配置 `KUBUDDY_OTEL_ENDPOINT` ⇒ 不装 provider、不连 collector
  ⇒ 本地开发零开销（全局 tracer/propagator 仍是 noop ⇒ 出站 span 不产生、
  traceparent 不注入）。
- 启用后：入站 Hertz 走 `hertzotel`（**提取** traceparent ⇒ 跨服务传播的接收端）、
  出站 apiserver/Helm 走 `pkg/cluster` 的 `traceTransport`（**注入**）、
  DB 走 `gormotel`、Redis 走 `redisotel`、OIDC 出站走 `httpotel`。

  | env | 默认 | 含义 |
  |---|---|---|
  | `KUBUDDY_OTEL_ENDPOINT` | （空 = 不启用） | OTLP 采集端 |
  | `KUBUDDY_OTEL_INSECURE` | `true` | 跳过 TLS（生产设 false） |
  | `KUBUDDY_OTEL_SAMPLE_RATE` | `1` | 采样率（0~1） |
  | `KUBUDDY_OTEL_SERVICE_NAME` | `kubuddy` | resource 的 service.name |

---
