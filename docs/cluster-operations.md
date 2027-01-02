# 集群运维、Agent 审批与迁移配置

请独立部署 KuBuddy v0.11.0 控制台和服务端，并将同一域名下的 API、MCP 和 WebSocket 路径直接转发到后端。服务端默认关闭静态目录，兼容旧版外部挂载时需显式配置 `STATIC_LOCATIONS` 或 `server.static_dir`。前端入口与操作示例见控制台仓库的 `docs/operations.md`。升级时先备份平台数据库及配置，再在测试集群按文末清单验证。

## 代理与套件

套件定义和资源包位于目标 Kubernetes 集群。仅浏览不会安装 CRD。读取已有安装时兼容 `kuboard.cn/v1` 和 `kubuddy.cn/v1`，新建兼容套件使用前者。目录与包由浏览器通过 HTTPS 匿名获取，离线可导入本地文件。给套件资源分配读权限前应确认嵌入清单和参数中是否含有凭据。

- 准备环境时需要相应 CRD 和名称空间读写权限。导入、应用、接管和卸载由当前账号逐项授权。清单可能含集群角色、存储、工作负载和其他 CRD。允许访问套件定义不代表可以创建它引用的对象。
- 代理发现识别 `proxy.kubuddy.cn` 和 `proxy.kuboard.cn` 注解以及数字端口、命名端口。访问需要目标服务代理权限。无 Service 对象读取权限时，发现响应不提供原始对象和 ClusterIP。
- v2 票据绑定用户和目标，包括集群、名称空间、服务、端口与协议。空闲期限 600 秒，活动时续签，绝对有效期受配置及 24 小时上限约束。过期、主体变化或目标不匹配时重新授权。排障时查看发现结果中的 `metrics`，不要记录票据、认证头或 Cookie。
- `/api/cluster.kubuddy.cn/v4/service-view/` 返回固定的隔离页面。反向代理应保留此路径、CSP 与禁止缓存的响应头。视图中的读取通过父窗口的私有通道与目标服务通信，写入需要用户确认。保留脚本和网络限制。旧插件如依赖控制台 DOM、第三方资源或 WebSocket，需单独验证。
- 预览和实际安装使用相同的参数渲染。预安装会等待 CRD 就绪。旧版 `policy/v1beta1` 中的空 PodDisruptionBudget 选择器在转换为 `policy/v1` 时移除，保留“不匹配任何 Pod”的语义。转换依据见 [Kubernetes API 迁移说明](https://kubernetes.io/docs/reference/using-api/deprecation-guide/#poddisruptionbudget-v125)。
- 安装按对象记录 `addons.kubuddy.cn/owner` 和 `addons.kubuddy.cn/inventory`。UID 或归属不再一致时，停止删除并人工核对。共享 CRD、名称空间和存储保留。客户端中断时先检查已创建对象及其归属，再重试原步骤。
- metrics-scraper 兼容 `kubuddy` 与 `kuboard` 名称空间。监控历史取决于采样器已有数据。新装采集器不会自动回填安装以前的历史。

## Pod 文件与资源变更

文件浏览器调用 `POST /k8s-upload/:clusterId/api/v1/namespaces/:namespace/pods/:pod/file-actions`。需要目标名称空间的 `create pods/exec` 权限。目录、权限、归档等行为取决于容器内的 shell、命令和容器用户的文件访问权限。精简镜像缺少依赖时应按错误提示处理。容器执行权限本身即可修改容器数据，请按最小权限授予。

| 操作 | 约束 |
| --- | --- |
| 列目录 | 最多 2,000 项，需明确容器和绝对路径 |
| 文本编辑 | 普通 UTF-8 文本，最大 256 KiB。写回时比较读取时的摘要，内容已变化则重新读取 |
| 归档 | 压缩包最大 16 MiB，最多 2,000 项，展开上限 64 MiB。拒绝越界、链接、重复路径及损坏的归档 |
| 修订恢复 | 核对历史与当前对象身份和版本，先做服务端预检。历史取决于可用审计快照。Secret 不提供内容恢复 |
| 关联复制 | 核对目标集群和名称空间，预检后逐项创建。部分已成功时按清单处置，避免覆盖同名对象 |
| Helm | 使用所选名称空间构造客户端与 Release。安装或升级前核对 Chart 自身显式指定的命名空间 |

## Agent 变更计划

### 上线顺序

1. 在 MCP 配置中检查工具清单、客户端身份、资源权限和人工审批流程。新增策略保存在 `approvalPolicy`。未配置策略时保持人工审批。
2. 使用治理页的试算功能输入用户、组、客户端和实际目标，核对命中的规则及判断依据。先选择 `shadow`。影子模式记录预计结果，仍按原有审批路径执行。
3. 核对近期计划及误匹配后，才按需切换到 `enforce`。需要恢复人工审批时设为 `off`。已有任务、审批与执行记录仍需单独检查。

以下示例作为 `approvalPolicy` 字段的值使用。替换示例中的内部 ID 和目标名称。控制台保存时会保留 MCP 其他配置并核对并发修改。

```json
{
  "mode": "shadow",
  "deny": [],
  "allow": [
    {
      "id": "qa-scale",
      "users": ["example-user-id"],
      "clusters": ["example-cluster-id"],
      "namespaces": ["qa"],
      "tools": ["scale_workload"],
      "apiGroups": ["apps"],
      "resources": ["deployments"],
      "names": ["example-web"],
      "minReplicas": 1,
      "maxReplicas": 3
    }
  ],
  "toolLanguage": "zh",
  "annotations": true,
  "structuredContent": true,
  "outputSchema": true
}
```

拒绝规则优先。不同维度同时满足，同一维度可列出多个精确值。不接受通配符。自动放行必须限定用户或组、集群、名称空间、工具及资源。仅低风险扩缩容、重启和回滚可进入自动放行路径，扩缩容须明确正数范围。每一步都需满足条件。策略不授予 Kubernetes 权限。

应用前检查工具、主体权限与对象基线。目标变化时应重新生成计划并核对影响。回滚会核对执行后的实际对象身份及版本，避免覆盖其他人的变更。分组只组织计划，各计划仍保留独立审批和执行凭据。未过期的待审批计划最多延期三次，每次 1 至 1,440 分钟。

### 接口与联调

治理接口位于 `/api/mcp.kubuddy.cn/v4/agent-governance` 下。按当前登录账号过滤可见范围。规则试算需要 MCP 配置读取权限。

| 方式 | 相对路径 | 用途 |
| --- | --- | --- |
| GET | 根路径 | 总览、接入与计划统计 |
| GET | `/impact/:planId` | 目标影响与相似历史 |
| POST | `/simulate` | 试算策略，不修改策略 |
| POST | `/groups` | 合并或拆分变更集 |
| POST | `/extend/:planId` | 延长待审批计划有效期 |

`GET /mcp` 通过认证后维持事件流。网关应关闭流式响应缓冲并将读取超时设得长于心跳间隔。订阅与取消订阅使用同一会话。通知提供变化线索，读取详情仍需要资源权限。

`list_clusters`、`list_namespaces`、`list_workloads`、`list_k8s`、`list_events`、`list_custom_resources` 和 `list_endpoints` 支持 `summary`、`table`、`full` 及分页。继续请求时保留原筛选条件并带上返回的 `continueToken`。工具语言支持 `zh`、`en`、`both`。输出 Schema 需要同时开启结构化结果。工具定义见 [MCP 清单](mcp-tools.json)。

## v3 迁移

迁移接口是 `POST /api/config.kubuddy.cn/v4/backup/migrate-v3`。仅具有完整平台、集群及名称空间权限的管理员可用。普通备份权限不足以建用户或授予角色。

1. 对内网、自签名或 HTTP 来源，先在服务端设置 `KUBUDDY_V3_ORIGINS`。使用逗号分隔的精确根地址，例如 `https://legacy.example.org,https://legacy2.example.org:8443`。一旦设置，只接受名单内的来源。优先采用受信任的 HTTPS。禁止路径、用户信息、查询、片段、链路本地目标及跨站跳转。来源凭据不进入迁移报告。
2. `source` 从 v3 读取当前凭据可见的对象，`inventory` 列出目标映射信息。若源端对访问密钥返回部分资源错误，检查警告，使用授权的密码登录或补充离线清单。旧密码、访问密钥、MFA 种子和集群凭据不随清单迁移。
3. 使用现有集群或重新提供可信 kubeconfig，`inspect` 以只读方式检查连接与授权。逐项选择明确匹配的主体和规则。无法等价表达的聚合角色、按名称限制、子资源、非资源 URL 或不支持的动词需人工处理，不应扩展为更宽权限。
4. `preview` 生成差异与摘要。确认后控制台调用正常的集群导入流程，核对返回 UID，`execute` 校验目标身份与预览摘要，再依次提交平台数据和集群授权。并发变化后重新预览。
5. 保存并核对只读报告。已创建的集群不会随平台或授权失败自动移除。每个事务只回滚自己的阶段。重试前核查已有用户和组、集群 UID、绑定与失败原因。已有账号保留原认证设置，新建本地账号需管理员重置密码。

## 验收建议

先执行 `make check`。具备 Docker 时，`./scripts/test-db-isolated.sh` 可在临时 MySQL 与 PostgreSQL 中验证持久化。浏览器验收请用空白测试集群，覆盖只读账号、仅代理账号、不同名称空间、同名冲突、安装中断、UID 替换、代理失效、仪表盘深层链接及迁移重放。业务集群应另行安排变更窗口。
