# KuBuddy 空库安装、授权复核与回切

[服务端 #149](https://github.com/tuxbuddy/kubuddy-service/issues/149) · [控制台 #119](https://github.com/tuxbuddy/kubuddy-frontend/issues/119) · [Go 复跑样例](https://github.com/tuxbuddy/kubuddy-sdk/tree/a6b8abb/go/examples/release-pair) · 2026-12-27 UTC

**结论**　0.6.0、0.6.1 的空库安装通过。两版发行包只在隔离可信环境试用。需要按命名空间隔离的共享控制台暂缓，直到同版本服务端和 Web 重新出包并复测。原因是基线中的跨命名空间列表和失效页面。下列本地源码结果不改变任何已发布包的能力。

## 对照组与来源

在 Linux arm64 容器里建独立数据库、独立应用和仅回环可达的入口。每次验证前固定服务端 release 的 `build-manifest.json`、镜像引用、对应 Web ZIP 和校验文件。在临时目录展开 ZIP，去掉最外层目录，按相对路径和 SHA-256 比较镜像 `/app/public`，两边文件数必须相同。用禁用缓存的 HTTP 请求核对根页与 index.html。新实例按[安装模板](../deploy/k8s-home/README.md)选择配置项，实际演练使用 Docker，未验证生产集群内安装。

表中的版本链接指向验收时使用的源码提交。镜像摘要仅用于核对当时的制品。当前安装包及适用范围见[版本说明](https://tuxbuddy.github.io/kubuddy/guide/versions.html)。

| 用途 | 服务端及来源 | 控制台与静态包 | Go 消费方 |
| --- | --- | --- | --- |
| 旧入口 | [0.5.5](https://github.com/tuxbuddy/kubuddy-service/commit/d2a8f178331be0d94b3f63ad3aacb6561c71c1b4) · `d2a8f17`，发行二进制与旧 Web 在 Alpine 3.25.1 本地装配。原 OCI 摘要未测 | [0.5.3](https://github.com/tuxbuddy/kubuddy-frontend/commit/486726019f40ff143c547e31807beddb64cf1b28)，593/593 | 原路径 go/v0.9.0 |
| 空库候选 | [0.6.0](https://github.com/tuxbuddy/kubuddy-service/commit/7d433dcaae4d9e38ef5b6fb74024f7cfa4870b96) · `7d433dc`，包含首次登录修复 | [0.6.0](https://github.com/tuxbuddy/kubuddy-frontend/commit/5512871d2a237b596102b2de529b1363c7bd40fc)，595/595 | 原组织路径 go/v0.10.0 |
| 更名后空库候选 | [0.6.1](https://github.com/tuxbuddy/kubuddy-service/commit/bff2fa10f3f9571ea06f5075d4b9657e3b13113e) · `bff2fa1`，继承上述修复 | [0.6.1](https://github.com/tuxbuddy/kubuddy-frontend/commit/75eb58817b550ca8c102aac25b85adc54c26fa2d)，595/595 | ku-sdk/go v0.10.1 |
| 复核授权边界 | [#152](https://github.com/tuxbuddy/kubuddy-service/pull/152) · `f0ef47a` 在更名后的源码上本地编译，替换仅发生在测试容器 | [#122](https://github.com/tuxbuddy/kubuddy-frontend/pull/122) 的测试构建 | ku-sdk/go v0.10.1 |

| 输入 | 已核对的文件校验值或镜像摘要 |
| --- | --- |
| 0.5.5 kubuddy-linux-arm64 | `b4e6a7b056b0f81134e4d0811d6fa46e8326340ab1477e92111c37055643853a` |
| 0.5.3 ZIP | `5d5d6a7b025ed25f4a9d535853eb7b0f67eea62159fdaa9ea1b45065f1649a8d` |
| 0.6.0 镜像 | `sha256:4d2fb6c359dfb194b61b4bee39b42008c55b1bd2496a400ac2e84027be992581` |
| 0.6.0 ZIP | `cedac031ee7d87e7d406bd38733462d7427979b745dae94ba148f77024b3efd8` |
| 0.6.1 镜像 | `sha256:c172c3abaff2924bdfccda5d3cc13f68ccb61bece746c25bf010e5aad42a336e` |
| 0.6.1 ZIP | `755c417f9033f125424dc4f445e94dd47cf39bd5e5d4809d7dcf22abbfac9e11` |

## 两次启动

1. 为每个组合单独创建空库和数据库用户。按 [README](../README.md) 配置数据库连接，仅第一次启动时向应用注入初始化口令。等待 19095 的 /readyz 与 9090 的根页同时就绪。
2. 登录前查询管理员的 `last_login_time IS NULL`。在测试事务中插入待审批计划，核对 `approved_at`、`apply_started_at`、`apply_finished_at` 均为空，回滚该事务。
3. 用本地账号登录，读取资料，提交新口令，验证旧口令失效。注销后再读资料。保留数据库，移除初始化环境变量并重建应用，核对进程环境，重新登录。凭据和请求体不要写进报告。

| 实例 | 登录前空值 | 首启登录 / 改密 / 注销后读资料 | 二启初始口令 / 新口令读资料 |
| --- | --- | --- | --- |
| 0.6.0 + PostgreSQL 16.16 | 4/4 | 200 / 200 / 401 | 401 / 200 |
| 0.6.0 + MySQL 8.0.46 | 4/4 | 200 / 200 / 401 | 401 / 200 |
| 0.6.1 + PostgreSQL 16.16 | 4/4 | 200 / 200 / 401 | 401 / 200 |
| 0.6.1 + MySQL 8.0.46 | 4/4 | 200 / 200 / 401 | 401 / 200 |

四组成功登录后管理员时间均变为非空。未测其他数据库。旧 0.5.5 的 PostgreSQL 空库首登遇到 `-infinity`，返回 500。回切使用独立的模拟存量库，提供已有登录时间的测试账号并以旧版 `-skip-ddl` 启动。没有对真实存量库执行转换，不能据此推断旧版可空库启动或新版本可原地升级。

## 重新登记与最小读权限

以下用 PostgreSQL 实例，分别登记同一座一次性 Kubernetes 1.31.0 集群。每个入口单独登记 CA、集群身份、观察策略、用户、组和角色。以独立客户端读取根对象、ReplicaSet、Pod 的 UID 和控制关系。测试根对象为 `phase-a/panel-api`，含两个容器。

| 检查 | 实际结果 |
| --- | --- |
| 回调 | 各入口独立设置允许的来源和客户端。旧路径为 `/api/anonymous.kuboard.cn/v4/oidc/callback`，新路径为 `/api/anonymous.kubuddy.cn/v4/oidc/callback`。本地模拟发现端点，三组均 302 至授权端、redirect_uri 精确匹配、带 state 和 nonce，取消后 302 至本入口 /login，未返回令牌。已恢复配置。企业 IdP 登录与证书轮换未测。 |
| 会话 | 0.5.5 与 0.6.0 本端资料 200，交换旧、新会话各自 401。另测注销失效。不可复用浏览器存储或把原凭据文件挂给新服务。 |
| 只读成员 | 控制台 cluster 元信息 get/list，目标集群 nodes、namespaces get/list，只在 phase-a 对 apps 下 deployments、replicasets 及核心 pods、services、events、endpoints 授予 get/list。未授写入。缺少节点与端点读取时导航可能收到 401。无角色用户不可读取集群。 |
| 授权变更 | 在同一命名空间分成两个角色再撤回、重新绑定时，兼容菜单可能漏掉后一个角色的资源，虽然实际读取仍获准。将上述命名空间规则放进一个角色后菜单恢复。不要通过扩大范围解决菜单问题。 |
| 发行包与修复 | 0.6.0 与 0.6.1 受限列表均不满足隔离要求。修复后实测管理员 3 条，受限成员 1 条（仅 phase-a），每页 1 条时第二页空且总数仍是 1，无角色与撤权后均为 0。直读 phase-a 为 200，default 为 401。撤权后前者也为 401，重新绑定恢复 1 条。另测当前和已删除记录的授权与分页。 |
| Go | 分开签发通用读取和受限观察凭据。新版本摘要及两容器、Pod UID 与事件根一致，目标外拒绝。重签后原观察凭据 40101。旧服务拒绝新聚合调用 40301。退回原消费方可读三个 UID，缺少父 UID 不推断关联。同步未完成时出现空结果或 50001，须等待资源同步并与独立真值比对。 |

## 冻结与回切记录

1. 冻结新提交、审批和消费端写入，清点待审批、已开始、执行中、已结束的计划与步骤。保存操作编号、目标 UID、最后状态与时间，逐项对照集群。演练两侧计划和步骤均为 0，未模拟在途变更。真实环境若存在未确定结果，保持冻结并逐项确认，不能自动重放。
2. 保存原镜像或二进制、静态包、入口配置和凭据引用。原 PostgreSQL 执行 `pg_dump -Fc`，在另一空库以 `pg_restore --exit-on-error --single-transaction` 恢复并核对。最后一次备份 120963 字节，还原耗时 2.17 秒。两侧均为 3 用户、10 角色、7 组角色绑定、2 用户组绑定、1 集群、0 计划和 0 步骤，原集群登记 ID 一致。保留原库与原服务独立可用。
3. 将浏览器入口切回旧服务与旧 Web，清掉候选缓存并重新认证，恢复旧回调及原 Go 程序与对应凭据。实验从打开原入口到核对部署树用时约 39.7 秒，含人工等待。独立客户端重读三种 UID，3/3 与切换前一致，未发现计划。此处只切换回环入口，未计 DNS、负载均衡和生产数据恢复。
4. 对照实际集群、审计记录和计划步骤后再决定解除冻结。数据库回退无法撤销已生效的集群变更。清理测试授权、回调、临时文件和演练集群。备份含认证数据，必须按敏感数据保管。

下一次推荐前，在新同版发行物复跑双库、静态文件、撤权、会话替换及回切。双集群关联、生产数据库迁移和可用性承诺另行验收。
