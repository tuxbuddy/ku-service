// Kubuddy v4 — Go (cloudwego/hz) 复刻版服务端入口。
//
// ⚠️ 本文件是**模板**：hz new 会重新生成 main.go，
//
//	因此真实内容放在 tools/templates/main.go.tmpl，由 tools/gen.sh 在生成后拷回 main.go。
package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	hzconfig "github.com/cloudwego/hertz/pkg/common/config"

	"github.com/oekit/bootstrap"
	nacos "github.com/oekit/bootstrap/nacos"
	"github.com/oekit/hertz/hertzotel"
	"github.com/oekit/logx"
	"github.com/oekit/tracing"

	"gorm.io/gorm"

	rpcrepo "github.com/tuxbuddy/kubuddy-service/biz/rpc"
	"github.com/tuxbuddy/kubuddy-service/biz/service"
	"github.com/tuxbuddy/kubuddy-service/pkg/auth"
	"github.com/tuxbuddy/kubuddy-service/pkg/cluster"
	"github.com/tuxbuddy/kubuddy-service/pkg/config"
	"github.com/tuxbuddy/kubuddy-service/pkg/db"
	"github.com/tuxbuddy/kubuddy-service/pkg/ddl"
	"github.com/tuxbuddy/kubuddy-service/pkg/middleware"
	"github.com/tuxbuddy/kubuddy-service/pkg/obs"
	"github.com/tuxbuddy/kubuddy-service/pkg/response"
	"github.com/tuxbuddy/kubuddy-service/pkg/static"
	"github.com/tuxbuddy/kubuddy-service/pkg/version"
)

var (
	// -config 是主配置路径（默认 etc/config.yaml，与同族项目/oekit 约定一致）。
	configFile = flag.String("config", config.DefaultPath, "配置文件路径")
	skipDDL    = flag.Bool("skip-ddl", false, "只校验现有 KuBuddy 数据库，跳过初始化")
)

func main() {
	flag.Parse()
	setupLogger()

	cfg, err := config.Load(*configFile)
	if err != nil {
		logx.Error("加载配置失败", "err", err)
		os.Exit(1)
	}

	// ---- Nacos 配置中心（issue #16）----
	//
	// 非敏感配置的托管面：启动期拉 dataId 合并 + 运行期 Listen 热更。
	// ⚠ 未配置 NACOS_ADDR ⇒ 零副作用（不连 Nacos、不拉配置、不监听）。
	// ⚠ prod 的 dataId 口径不合规 ⇒ fail-fast（平台强校验：不用 dev dataId 起 prod）。
	// ⚠ 其它失败（连不上 / 拉取失败 / 解析失败）⇒ 回落本地配置 + WARN，不阻断启动。
	//
	// dbHandle 用原子指针：热更回调跑在监听 goroutine 里，而连接池在主 goroutine
	// 里建 ⇒ 直接捕获变量会构成数据竞争。
	var dbHandle atomic.Pointer[gorm.DB]
	remoteApplied, err := config.StartNacosConfig(context.Background(), cfg, func(c *config.Config) {
		// 热更回调：日志级别 / 访问日志 / 机器凭据开关 / Helm 状态目录立即生效；
		// DB 连接池上限落到已建的连接池。
		applyLogLevel(c.LogLevel)
		middleware.SetAccessLogEnabled(c.AccessLogEnabled())
		middleware.SetAccessKeyRESTEnabled(c.AuthAcceptAccessKeyEnabled())
		service.SetHelmStateDir(c.HelmStateDir)
		if d := dbHandle.Load(); d != nil {
			// gorm v1.31 的 DB 是**方法**（返回底层 *sql.DB）⇒ 连接池上限
			// 要落到 *sql.DB 上（SetMaxOpenConns / SetMaxIdleConns）。
			if sqlDB, err := d.DB(); err == nil && sqlDB != nil {
				sqlDB.SetMaxOpenConns(c.DBMaxOpen)
				sqlDB.SetMaxIdleConns(c.DBMaxIdle)
			}
		}
	})
	if err != nil {
		logx.Error("Nacos 配置中心强校验失败，终止启动", "err", err)
		os.Exit(1)
	}
	if remoteApplied {
		logx.Info("Nacos 配置中心已应用远端非敏感配置", "dataId", cfg.ConfigDataID())
	}
	applyLogLevel(cfg.LogLevel)
	logx.Info("配置就绪", "port", cfg.Port, "db", cfg.Redact(), "sqlMode", cfg.SQLMode)

	// 散落在各包的环境变量读取统一收敛到 pkg/config（YAML 与 env 统一解析），
	// 启动时把最终值注入消费方（详见 etc/config.yaml）。
	response.SetTimezone(cfg.Timezone)
	middleware.SetAccessLogEnabled(cfg.AccessLogEnabled())
	middleware.SetAccessKeyRESTEnabled(cfg.AuthAcceptAccessKeyEnabled())
	service.SetHelmStateDir(cfg.HelmStateDir)

	// 指标面（issue #17 判据 1）：注册到 oekit/metrics 的 Registry —— 与平台
	// 5 服务同款抓取面（kube-prometheus-stack 抓 19095 的 /metrics）。
	// ⚠ 抓取面**只在 19095 独立端口**（主端口不能新增路径 ⇒ 对拍契约零影响）。
	obs.Init()

	// ---- OTel 链路（issue #17 判据 2）----
	//
	// ⚠ **默认不启用**：未配置 KUBUDDY_OTEL_ENDPOINT ⇒ 不装 provider、不连
	// collector ⇒ 本地开发零开销（全局 tracer/propagator 仍是 noop ⇒ 出站
	// span 不产生、traceparent 不注入）。
	// ⚠ 启用后：入站 Hertz 走 hertzotel（**提取** traceparent ⇒ 跨服务传播的
	// 接收端）、出站 apiserver/Helm 走 pkg/cluster 的 traceTransport（**注入**）、
	// DB 走 gormotel、Redis 走 redisotel、OIDC 走 httpotel。
	var otelProvider tracing.Provider
	otelEnabled := false
	if strings.TrimSpace(cfg.OtelEndpoint) != "" {
		provider, err := tracing.Init(tracing.Config{
			ServiceName: cfg.OtelServiceName,
			Endpoint:    cfg.OtelEndpoint,
			Insecure:    cfg.OtelInsecure,
			SampleRate:  cfg.OtelSampleRate,
		})
		if err != nil {
			logx.Error("初始化 OTel 链路失败，终止启动", "err", err)
			os.Exit(1)
		}
		otelProvider = provider
		otelEnabled = true
		logx.Info("OTel 链路已启用", "endpoint", cfg.OtelEndpoint,
			"sampleRate", cfg.OtelSampleRate, "service", cfg.OtelServiceName)
	}

	// 出站 apiserver 调用的可配置参数（issue #30 判据 4）。
	//
	// ⚠ pkg/config **不能** import pkg/cluster（pkg/cluster → pkg/db → pkg/config
	// 已构成环）⇒ 映射在这里手写装配（仓内唯一起点）。
	cluster.SetOutboundOptions(cluster.OutboundOptions{
		MaxIdleConnsPerHost:   cfg.OutboundMaxIdleConnsPerHost,
		MaxConnsPerHost:       cfg.OutboundMaxConnsPerHost,
		IdleConnTimeout:       cfg.OutboundIdleConnTimeout,
		ConnectTimeout:        cfg.OutboundConnectTimeout,
		ResponseHeaderTimeout: cfg.OutboundResponseHeaderTimeout,
		RetryMax:              cfg.OutboundRetryMax,
		RetryBackoff:          cfg.OutboundRetryBackoff,
	})
	logx.Info("出站 apiserver 参数已生效",
		"maxIdleConnsPerHost", cfg.OutboundMaxIdleConnsPerHost,
		"maxConnsPerHost", cfg.OutboundMaxConnsPerHost,
		"idleConnTimeout", cfg.OutboundIdleConnTimeout,
		"connectTimeout", cfg.OutboundConnectTimeout,
		"responseHeaderTimeout", cfg.OutboundResponseHeaderTimeout,
		"retryMax", cfg.OutboundRetryMax,
		"retryBackoff", cfg.OutboundRetryBackoff)

	// ---- 数据库 ----
	database, err := db.New(cfg)
	if err != nil {
		logx.Error("连接数据库失败", "err", err)
		os.Exit(1)
	}
	// 交给配置热更回调（issue #16）：连接池建好后才能被热更调整。
	dbHandle.Store(database)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	if err := db.Ping(ctx, database); err != nil {
		cancel()
		logx.Error("数据库探活失败", "err", err)
		os.Exit(1)
	}
	cancel()

	if !*skipDDL {
		if err := ddl.Run(database, string(cfg.SQLMode), cfg.AdminDefaultPassword); err != nil {
			logx.Error("执行数据库脚本失败", "err", err)
			os.Exit(1)
		}
	} else {
		if err := ddl.Validate(database); err != nil {
			logx.Error("校验 KuBuddy 数据库失败", "err", err)
			os.Exit(1)
		}
	}

	svc := service.New(database, cfg)
	if err := svc.ConfigureClusterSyncScopes(cfg.ClusterSyncScopes); err != nil {
		logx.Error("kubuddy.cluster_sync_scopes 配置失败，终止启动", "err", err)
		os.Exit(1)
	}
	service.SetGlobal(svc)
	// 多端登录开关（对齐原版 KubuddyUserAuthorityCacheSupport:91-97 的
	// staleLoginEnabled = !configLogin.isAllowMultipleLogins()）：
	// 置 true ⇒ 不再把"其他窗口登录"的旧会话踢出。
	auth.SetAllowMultipleLoginsProvider(func() bool {
		return svc.Conf.LoadConfigLogin().AllowMultipleLogins
	})
	// 弱密钥自愈（ISSUE-012，原 DelegateJwtEncoder/Decoder @PostConstruct）：
	// 行缺失 ⇒ 终止启动（IllegalStateException 等价）；其余失败不阻断。
	if err := svc.HealSecurityConfig(); err != nil {
		logx.Error("SECURITY: JWT 密钥自愈失败，终止启动", "err", err)
		os.Exit(1)
	}

	// 调度 leader 租约（ISSUE-007）：抢占 kb_instance_runtime 单槽位。
	// 单实例部署 ⇒ 恒为 leader（与原版 SingleInstanceSchedulerLeader 恒真一致）；
	// 多实例部署 ⇒ 只有租约持有者执行调度类 worker。
	svc.StartLeaderLease()
	// 系统配置跨实例缓存失效监听（#166：多副本下任一实例更新配置，其它实例尽快失效本地缓存）
	svc.StartSystemConfigWatchWorker()
	// 权限缓存跨实例失效监听（#168：多副本下授权/撤权/禁用/删除在其它实例尽快生效）
	svc.StartAuthorityWatchWorker()
	// 集群健康检查后台 worker（原版 ClusterHealthChecker @Scheduled(fixedRate=30s)）
	svc.StartHealthWorker()
	svc.StartClusterSyncWorker()
	// 审计月表运维 worker（原 AuditEventTableOperator @Scheduled(cron 每小时)）
	svc.StartAuditTableWorker()
	// deleted-data 清理 worker（原 SyncTaskDeletedDataCleanup @Scheduled(cron 每日3:15)）
	svc.StartSyncDeletedCleanupWorker()
	// 变更计划崩溃恢复（ISSUE-010，原 McpChangePlanRecoveryTask @Scheduled(fixedDelay=60s)）
	svc.StartChangePlanRecoveryWorker()
	// plan 事件日志清理（原 McpPlanEventCleanupTask @Scheduled(fixedDelay=1h, initialDelay=5min)）
	svc.StartPlanEventCleanupWorker()
	// Helm 上传临时文件清扫：用户放弃表单后 uploadID 不再被访问 ⇒ 原本的
	// 「按 ID 访问才判过期」永不触发，/tmp 里的 .tgz 永久堆积。
	svc.StartHelmUploadSweepWorker()
	// Helm 市场定时刷新（原 HelmMarketScheduledConfig.refreshAllRepos，30min、leader 门控）
	svc.StartHelmMarketRefreshWorker()
	// 独立日志流式端口（ISSUE-004：Hertz(netpoll) 下 chunked/hijack 不工作，标准库实现）
	svc.StartLogStreamServer()

	// ---- HTTP 服务 ----
	//
	// ⚠ OTel 入站链路组件（issue #17）：**仅在启用链路时**挂 —— 未启用时入站
	// 路径与改动前逐字一致（对拍契约零影响）。
	serverOpts := []hzconfig.Option{
		server.WithHostPorts(":" + strconv.Itoa(cfg.Port)),
		// 原 spring.servlet.multipart.max-file-size=50MB / max-request-size=55MB，
		// 这里留出余量；读写超时对齐原 request-timeout: 1800000（30 分钟）。
		server.WithMaxRequestBodySize(64 << 20),
		server.WithReadTimeout(cfg.RequestIdle),
		server.WithWriteTimeout(cfg.RequestIdle),
		// Spring 的 PathPatternParser 默认**不匹配尾斜杠**（/api/x/ → 404），
		// 而 Hertz 默认会把 /api/x/ 301 重定向到 /api/x。关掉才与原版一致。
		server.WithRedirectTrailingSlash(false),
		// 原版（Tomcat）响应无 Server 头；hertz 默认写 "Server: hertz" ⇒ 关掉。
		{F: func(o *hzconfig.Options) { o.NoDefaultServerHeader = true }},
	}
	var serverTracing hertzotel.ServerTracing
	if otelEnabled {
		// Option 与 Middleware 必须**成对**装（只挂 Middleware 不装 Option ⇒
		// 静默不产 span；hertzotel 自带缺失诊断）。
		serverTracing = hertzotel.NewServerTracing()
		serverOpts = append(serverOpts, serverTracing.Option)
	}
	h := server.New(serverOpts...)
	if otelEnabled {
		h.Use(serverTracing.Middleware)
	}
	h.Use(middleware.RequestID())
	// 访问日志：紧跟 RequestID（rid 已写进 KV 可关联）、排在 Recovery 之前
	//（整条链含 Contract 短路与 panic→500 都在其内，被闸拦掉的请求也有日志）。
	// 只读中间件 —— 不改状态码/响应头/响应体，与原版对拍零影响；
	// 开关见配置项 log.access_log（etc/config.yaml）。
	// ⚠️ 本段必须与 tools/templates/main.go.tmpl 逐字一致（gen.sh 门禁）。
	h.Use(middleware.AccessLog())
	// 请求耗时/计数观测（issue #17 判据 1：请求延迟分位）；**只读中间件**
	// （不改状态码 / 响应体 / 响应头）⇒ 对拍契约零影响。
	h.Use(middleware.Metrics())
	h.Use(middleware.Recovery())
	// MCP 总开关与请求体上限（对齐原版 McpAuthenticationFilter 的前两个分支）。
	// 必须排在 Contract 之前：原版「未启用 ⇒ 404」与「请求体超限 ⇒ 413」
	// 都排在「无凭据 ⇒ 401」之前。
	h.Use(middleware.McpGuard(svc.Conf))
	// CORS：原版只在 MCP 安全链上注册 CorsFilter（白名单取自
	// ConfigMcp.corsAllowedOrigins，空表 ⇒ 全部跨域请求 403）；
	// 非 MCP 路径**不发任何** Access-Control-* 头。
	h.Use(middleware.McpCORS(svc.Conf))
	h.Use(middleware.Timeout(cfg.RequestIdle))
	// 登录/OIDC 限流（对齐原 LoginRateLimitFilter / OidcRateLimitFilter）。
	// 429 直接短路 ⇒ 不带 RID/安全 6 头（与原版过滤器落盘形态一致）。
	h.Use(middleware.LoginRateLimit(svc.Conf))
	h.Use(middleware.OidcRateLimit(svc.Conf))
	// 契约预检闸：方法闸/mcp 闸/RID+安全6+Bearer/CSRF/授权/at/K8s 边界/
	// 405·400 预检（对齐原 Spring SecurityFilterChain + AuditFilter + 框架层）。
	// 终止链路在此内联发响应（形态见 pkg/response/render.go）。
	h.Use(middleware.Contract(svc.Keys, cfg.StaticDir, database))
	// gzip 响应压缩（ISSUE-048，原版 Tomcat compression.enabled）：紧跟 Contract
	// 之后、业务 handler 之前——本中间件的 c.Next 包住 Auth/审计/静态/路由，
	// 后置压缩在响应全部成型后执行；Hertz 的响应头序列化发生在整条链跑完之后
	// （http1/resp/response.go Write，按最终 body 长度回填 CL），此时改 CL 有效。
	// ⚠️ Hertz c.Abort 语义：Contract 自身短路的响应不再推进链 ⇒ 不经本中间件
	//（其短路体均为固定小 JSON 或 problem+json，不在 7-mime 列表，无实际缺口）。
	// ⚠️ 本段必须与 tools/templates/main.go.tmpl 逐字一致（gen.sh 门禁）。
	h.Use(middleware.Gzip())
	h.Use(middleware.NewAuth(svc.Keys, database).Handler())
	// 审计写入（对齐原 AuditFilter：/api/* + /k8s-api/*，认证后收集，同步落月表）
	h.Use(svc.NewAudit())

	// Only serve externally mounted console assets when explicitly configured.
	if cfg.StaticDir != "" {
		h.Use(static.New(cfg.StaticDir).Handler())
	}

	register(h)
	svc.RegisterRoutes(h)
	// 无路由命中（POST/PUT/… 页面域、未注册路径）⇒ 静态资源处理器（404nost / 405spa）
	h.NoRoute(func(ctx context.Context, c *app.RequestContext) { static.NotFound(c) })

	// ⚠️ 这行必须引用 version.Commit()/version.BuildTime()：
	//   pkg/version 里的 commit/buildTime 是**没有任何业务代码引用的包级变量**，
	//   链接器把它们当死代码删掉 ⇒ ldflags 的
	//   -X .../pkg/version.commit=... 与 -X .../pkg/version.buildTime=...
	//   目标符号不存在 ⇒ **静默失效**（2026-12-12 实测：发布产物里既没有 commit
	//   也没有 buildTime，只有 version；go tool nm 里也只有 version 一个符号）。
	//   ⇒ 产物无法回溯到构建提交。引用一次即可让符号存活，注入值才会进二进制。
	logx.Info("KuBuddy 服务启动",
		"addr", ":"+strconv.Itoa(cfg.Port),
		"version", service.Version(),
		"commit", version.Commit(),
		"buildTime", version.BuildTime())

	// ---- 生命周期 ----
	// bootstrap 接收终止信号。先停后台任务并交还租约，再注销服务、
	// 等待客户端缓存过期，最后由 RunListeners 注册的资源关闭监听。
	opts := []bootstrap.BootstrapperOption{
		bootstrap.WithServiceName("kubuddy"),
		// 原 Shutdown 用 context.Background()（无超时上限）；这里保守取 30s 兜底，
		// 避免 SSE 长连接把关停拖到不确定时长。
		bootstrap.WithShutdownTimeout(30 * time.Second),
		// 优雅关闭时释放 leader 单槽位（对齐原版 MultiInstanceDetector.stop → release）：
		// 另一实例可立即接管，不必等 TTL 自然过期。
		// 关停次序（ISSUE-046）：先停后台 worker → 释放租约 → 关 HTTP。
		// bootstrap 钩子按注册顺序（FIFO）执行，故本钩子必须排在 leader-lease 之前。
		bootstrap.WithShutdownHook("stop-workers", func(ctx context.Context) error {
			return svc.StopWorkers(ctx)
		}),
		bootstrap.WithShutdownHook("leader-lease", func(ctx context.Context) error {
			return svc.ReleaseLeaderLease()
		}),
		// 服务发现等待期仍能处理请求。监听和后台任务均退出后再提交追踪。
		bootstrap.WithComponent(&bootstrap.ShutdownHookComponent{
			ComponentName: "otel-shutdown", Late: true, Hook: func(ctx context.Context) error {
				if otelProvider == nil {
					return nil
				}
				return otelProvider.Shutdown(ctx)
			},
		}),
	}

	// HTTP 与 RPC 各用独立的注册名。保留组件可检查本次进程是否实际注册。
	var registered func() bool
	if httpCfg, enabled := cfg.NacosBootstrap(); enabled {
		rpcCfg, _ := cfg.NacosRPCBootstrap()
		httpNNS := &nacos.NNSComponent{NacosCfg: httpCfg, Port: cfg.Port}
		rpcNNS := &nacos.NNSComponent{NacosCfg: rpcCfg, Port: cfg.RPCPort}
		opts = append(opts, bootstrap.WithComponent(httpNNS), bootstrap.WithComponent(rpcNNS))
		registered = func() bool {
			for _, component := range []*nacos.NNSComponent{httpNNS, rpcNNS} {
				if state := component.RegistrationState(); state != nil && state.Phase == nacos.PhaseRegistered {
					return true
				}
			}
			return false
		}
		logx.Info("Nacos 服务注册已启用", "http", httpCfg.ServiceName, "rpc", rpcCfg.ServiceName,
			"namespace", httpCfg.NamespaceId, "drain", cfg.NacosDrain)
	}
	b, err := bootstrap.New(opts...)
	if err != nil {
		logx.Error("初始化生命周期失败", "err", err)
		os.Exit(1)
	}
	if err := b.Run(func(app *bootstrap.App) error {
		rpcrepo.RunListeners(app, h, svc, cfg.RPCPort, cfg.NacosDrain, registered)
		return nil
	}); err != nil {
		logx.Error("服务异常退出", "err", err)
		os.Exit(1)
	}
}

// applyLogLevel 用配置里的日志级别重建日志门面（issue #16 的 Nacos 托管面）。
//
// 为什么要在 setupLogger 之后再做一次：setupLogger 必须在 config.Load 之前跑
// （配置装载失败的报错也要有日志门面）⇒ 那时还没有配置里的级别 ⇒ 这里在配置
// 就绪后按**最终**配置（本地 + Nacos 远端）重建一次。
func applyLogLevel(level string) {
	v := strings.ToLower(strings.TrimSpace(level))
	switch v {
	case "":
		return
	case "debug", "info", "warn", "error":
	default:
		// 非法级别：保持现状（不猜、不静默降级成 debug）。
		return
	}
	_ = os.Setenv("LOG_LEVEL", strings.ToUpper(v))
	handler := slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug})
	logx.SetDefault(logx.NewSlogLogger("kubuddy", logx.WithHandler(handler)))
}

func setupLogger() {
	// 日志门面 = oekit logx：业务调用统一经 logx 分发，后端仍是原 TextHandler
	//（日志格式不变）；logx 每行附加 service/caller 字段（logx 标准口径）。
	// 级别双闸门等价：logx 在 emit 前 ShouldLog 判级（BaseLogger.Level，
	// 由 NewSlogLogger 构造时读 LOG_LEVEL），slog Handler 端再判一次
	//（恒 Debug = 不拦）——原版语义是 Handler 单闸，两闸对最终输出的过滤
	handler := slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug})
	logx.SetDefault(logx.NewSlogLogger("kubuddy", logx.WithHandler(handler)))
}
