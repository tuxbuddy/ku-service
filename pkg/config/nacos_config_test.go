package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

// TestResolveConfigDataID 钉住平台口径：<svc>[-prod].yaml。
func TestResolveConfigDataID(t *testing.T) {
	if got := ResolveConfigDataID("dev"); got != "kubuddy.yaml" {
		t.Fatalf("dev namespace 的 dataId 应为 kubuddy.yaml，实际 %q", got)
	}
	if got := ResolveConfigDataID("default"); got != "kubuddy.yaml" {
		t.Fatalf("非 prod namespace 的 dataId 应为 kubuddy.yaml，实际 %q", got)
	}
	if got := ResolveConfigDataID(ProdNamespaceID); got != "kubuddy-prod.yaml" {
		t.Fatalf("prod namespace 的 dataId 应为 kubuddy-prod.yaml，实际 %q", got)
	}
}

// TestValidateConfigDataID 钉住 prod 强校验（判据 2）。
func TestValidateConfigDataID(t *testing.T) {
	// 非 prod：一律放行。
	if err := ValidateConfigDataID("dev", "kubuddy.yaml"); err != nil {
		t.Fatalf("非 prod namespace 不应报错: %v", err)
	}
	// prod + 非 -prod ⇒ 报错（fail-fast 的依据）。
	if err := ValidateConfigDataID(ProdNamespaceID, "kubuddy.yaml"); err == nil {
		t.Fatal("prod namespace 用 dev dataId 应报错")
	}
	if err := ValidateConfigDataID(ProdNamespaceID, ""); err == nil {
		t.Fatal("prod namespace 空 dataId 应报错")
	}
	// prod + -prod 口径 ⇒ 放行（带或不带 .yaml 都接受）。
	if err := ValidateConfigDataID(ProdNamespaceID, "kubuddy-prod.yaml"); err != nil {
		t.Fatalf("prod dataId 应放行: %v", err)
	}
	if err := ValidateConfigDataID(ProdNamespaceID, "kubuddy-prod"); err != nil {
		t.Fatalf("prod dataId（无 .yaml）应放行: %v", err)
	}
}

// TestConfigDataIDPrefersExplicit 显式 NACOS_DATA_ID 优先于推导。
func TestConfigDataIDPrefersExplicit(t *testing.T) {
	c := &Config{NacosNamespaceID: "dev"}
	if got := c.ConfigDataID(); got != "kubuddy.yaml" {
		t.Fatalf("应推导为 kubuddy.yaml，实际 %q", got)
	}
	c.NacosDataId = "custom.yaml"
	if got := c.ConfigDataID(); got != "custom.yaml" {
		t.Fatalf("显式配置应优先，实际 %q", got)
	}
}

// TestApplyInfraOverrides 应用白名单内的远端配置。
func TestApplyInfraOverrides(t *testing.T) {
	c := &Config{
		Port:          9090,
		LogLevel:      "info",
		LogStreamPort: 19095,
		RequestIdle:   30 * time.Minute,
		DBURL:         "jdbc:mysql://localhost:3306/kubuddy",
		DBUser:        "kubuddy",
		DBPassword:    "local-secret",
		DBMaxOpen:     50,
		DBMaxIdle:     10,
		RedisNodes:    []string{"localhost:6379"},
		RedisDB:       0,
	}
	port := 8080
	logLevel := "debug"
	logStreamPort := 19096
	idle := "45m"
	url := "jdbc:mysql://db.internal:3306/kubuddy"
	maxOpen := 120
	maxIdle := 30
	nodes := []string{"redis-a:6379", "redis-b:6379"}
	redisDB := 3
	c.ApplyInfraOverrides(&InfraOverrides{
		Port:          &port,
		LogLevel:      &logLevel,
		LogStreamPort: &logStreamPort,
		RequestIdle:   &idle,
		Database: &InfraDatabase{
			URL:          &url,
			MaxOpenConns: &maxOpen,
			MaxIdleConns: &maxIdle,
		},
		Redis: &InfraRedis{Nodes: &nodes, DB: &redisDB},
	})
	if c.Port != 8080 {
		t.Fatalf("Port 应被远端覆盖，实际 %d", c.Port)
	}
	if c.LogLevel != "debug" {
		t.Fatalf("LogLevel 应被远端覆盖，实际 %q", c.LogLevel)
	}
	if c.LogStreamPort != 19096 {
		t.Fatalf("LogStreamPort 应被远端覆盖，实际 %d", c.LogStreamPort)
	}
	if c.RequestIdle != 45*time.Minute {
		t.Fatalf("RequestIdle 应被远端覆盖，实际 %s", c.RequestIdle)
	}
	if c.DBURL != url {
		t.Fatalf("DBURL 应被远端覆盖，实际 %q", c.DBURL)
	}
	if c.DBMaxOpen != 120 || c.DBMaxIdle != 30 {
		t.Fatalf("连接池上限应被远端覆盖，实际 open=%d idle=%d", c.DBMaxOpen, c.DBMaxIdle)
	}
	if len(c.RedisNodes) != 2 || c.RedisNodes[0] != "redis-a:6379" {
		t.Fatalf("Redis 节点应被远端覆盖，实际 %v", c.RedisNodes)
	}
	if c.RedisDB != 3 {
		t.Fatalf("RedisDB 应被远端覆盖，实际 %d", c.RedisDB)
	}
	// ⚠ 敏感值**不在白名单** ⇒ 远端改不了。
	if c.DBPassword != "local-secret" {
		t.Fatalf("DB 口令不应被远端改动，实际 %q", c.DBPassword)
	}
	if c.DBUser != "kubuddy" {
		t.Fatalf("DB 用户名不应被远端改动，实际 %q", c.DBUser)
	}
}

// TestApplyInfraOverridesRecomputesSQLMode 钉住 #98：Nacos 远端把 database.url
// 跨方言覆盖后必须重算 SQLMode，否则 db.New 会按旧方言拼出错误驱动的 DSN。
func TestApplyInfraOverridesRecomputesSQLMode(t *testing.T) {
	c := &Config{
		DBDriver: "mysql", DBURL: "jdbc:mysql://localhost:3306/kubuddy",
		DBUser: "kubuddy", DBPassword: "p", Timezone: "Asia/Shanghai",
	}
	c.normalize()
	if c.SQLMode != SQLModeMySQL {
		t.Fatalf("初始 SQLMode = %q, want mysql", c.SQLMode)
	}

	pgURL := "jdbc:postgresql://pgh:5432/kb?sslmode=require"
	c.ApplyInfraOverrides(&InfraOverrides{Database: &InfraDatabase{URL: &pgURL}})
	if c.SQLMode != SQLModePostgre {
		t.Fatalf("远端改成 PG URL 后 SQLMode = %q, want postgre", c.SQLMode)
	}
	if dsn := c.GormDSN(); strings.Contains(dsn, "@tcp(") ||
		!strings.Contains(dsn, "host=pgh") || !strings.Contains(dsn, "sslmode=require") {
		t.Fatalf("PG DSN 仍按 MySQL 形态生成: %q", dsn)
	}

	ogURL := "jdbc:opengauss://ogh:5432/kb"
	c.ApplyInfraOverrides(&InfraOverrides{Database: &InfraDatabase{URL: &ogURL}})
	if c.SQLMode != SQLModeOpenGauss {
		t.Fatalf("远端改成 openGauss URL 后 SQLMode = %q, want opengauss", c.SQLMode)
	}

	myURL := "jdbc:mysql://myh:3306/kb"
	c.ApplyInfraOverrides(&InfraOverrides{Database: &InfraDatabase{URL: &myURL}})
	if c.SQLMode != SQLModeMySQL {
		t.Fatalf("远端切回 MySQL 后 SQLMode = %q, want mysql", c.SQLMode)
	}
	if dsn := c.GormDSN(); !strings.Contains(dsn, "@tcp(myh:3306)") {
		t.Fatalf("MySQL DSN 生成错误: %q", dsn)
	}

	// 热更只告警不改 SQLMode（连接已建、方言切换需重启生效）。
	hotURL := "jdbc:postgresql://late:5432/kb"
	c.ApplyHotOverrides(&InfraOverrides{Database: &InfraDatabase{URL: &hotURL}})
	if c.SQLMode != SQLModeMySQL {
		t.Fatalf("热更不应改变运行中 SQLMode，实际 %q", c.SQLMode)
	}
}

// TestInfraOverridesIgnoreSensitiveKeys 远端 YAML 写了敏感键也**不会被解析**
// （判据 5 的类型级保证）。
func TestInfraOverridesIgnoreSensitiveKeys(t *testing.T) {
	raw := "" +
		"port: 8080\n" +
		"db_password: leaked-from-nacos\n" +
		"database:\n" +
		"  url: jdbc:mysql://db.internal:3306/kubuddy\n" +
		"  password: leaked-too\n" +
		"redis:\n" +
		"  nodes: [redis-a:6379]\n" +
		"  password: leaked-redis\n"
	var ov InfraOverrides
	if err := yaml.Unmarshal([]byte(raw), &ov); err != nil {
		t.Fatalf("解析远端 YAML 失败: %v", err)
	}
	c := &Config{DBPassword: "local-secret", RedisPassword: "local-redis"}
	c.ApplyInfraOverrides(&ov)
	if c.DBPassword != "local-secret" {
		t.Fatalf("远端 db_password 不应进入进程，实际 %q", c.DBPassword)
	}
	if c.RedisPassword != "local-redis" {
		t.Fatalf("远端 redis password 不应进入进程，实际 %q", c.RedisPassword)
	}
	if c.Port != 8080 {
		t.Fatalf("非敏感字段应被应用，实际 %d", c.Port)
	}
	if c.DBURL != "jdbc:mysql://db.internal:3306/kubuddy" {
		t.Fatalf("database.url 应被应用，实际 %q", c.DBURL)
	}
}

// TestApplyHotOverrides 热更只应用可热更子集。
func TestApplyHotOverrides(t *testing.T) {
	c := &Config{Port: 9090, LogLevel: "info", LogStreamPort: 19095, DBMaxOpen: 50, DBMaxIdle: 10}
	port := 8080
	logLevel := "debug"
	logStreamPort := 19096
	maxOpen := 200
	url := "jdbc:mysql://other:3306/kubuddy"
	c.ApplyHotOverrides(&InfraOverrides{
		Port:          &port,
		LogLevel:      &logLevel,
		LogStreamPort: &logStreamPort,
		Database:      &InfraDatabase{URL: &url, MaxOpenConns: &maxOpen},
	})
	// 可热更：日志级别 + 连接池上限。
	if c.LogLevel != "debug" {
		t.Fatalf("LogLevel 应可热更，实际 %q", c.LogLevel)
	}
	if c.DBMaxOpen != 200 {
		t.Fatalf("连接池上限应可热更，实际 %d", c.DBMaxOpen)
	}
	// 需重启：端口与 DSN **不**被热更改写（只记 WARN）。
	if c.Port != 9090 {
		t.Fatalf("端口不应被热更改写，实际 %d", c.Port)
	}
	if c.LogStreamPort != 19095 {
		t.Fatalf("探针端口不应被热更改写，实际 %d", c.LogStreamPort)
	}
	if c.DBURL != "" {
		t.Fatalf("DSN 不应被热更改写，实际 %q", c.DBURL)
	}
}

// TestApplyInfraOverridesIllegalDuration 非法时长 ⇒ 保留本地值（不写坏配置）。
func TestApplyInfraOverridesIllegalDuration(t *testing.T) {
	c := &Config{RequestIdle: 30 * time.Minute, DBMaxLife: time.Hour}
	bad := "not-a-duration"
	c.ApplyInfraOverrides(&InfraOverrides{RequestIdle: &bad})
	if c.RequestIdle != 30*time.Minute {
		t.Fatalf("非法 request_idle 应保留本地值，实际 %s", c.RequestIdle)
	}
	badLife := "xx"
	c.ApplyInfraOverrides(&InfraOverrides{Database: &InfraDatabase{MaxLifetime: &badLife}})
	if c.DBMaxLife != time.Hour {
		t.Fatalf("非法 max_lifetime 应保留本地值，实际 %s", c.DBMaxLife)
	}
}

// TestNacosConfigBootstrapDisabled 未配置 Nacos ⇒ 零副作用。
func TestNacosConfigBootstrapDisabled(t *testing.T) {
	c := &Config{}
	if _, ok := c.NacosConfigBootstrap(); ok {
		t.Fatal("未配置 NACOS_ADDR 时不应启用配置中心")
	}
	c.NacosAddr = "nacos.internal:8848"
	c.NacosNamespaceID = "dev"
	b, ok := c.NacosConfigBootstrap()
	if !ok {
		t.Fatal("配置了 NACOS_ADDR 应启用配置中心")
	}
	if b.DataId != "kubuddy.yaml" {
		t.Fatalf("dataId 应为 kubuddy.yaml，实际 %q", b.DataId)
	}
}

// TestNacosConfigFullSchemaMapsSafeFields 覆盖 etc/config.yaml 同名分节的全量
// 非敏感配置（server / log / database / cache / outbound / otel / kubuddy /
// helm / auth）；敏感字段不在 NacosConfig 类型里 ⇒ 远端写了也不能生效。
func TestNacosConfigFullSchemaMapsSafeFields(t *testing.T) {
	c := &Config{
		DBUser:               "local-user",
		DBPassword:           "local-db-secret",
		RedisPassword:        "local-redis-secret",
		NacosAddr:            "local-nacos:8848",
		NacosUsername:        "local-nacos-user",
		NacosPassword:        "local-nacos-secret",
		AdminDefaultPassword: "local-admin-secret",
	}
	raw := `
server:
  port: 18080
  rpc_port: 18091
  log_stream_port: 18095
  static_dir: /srv/public
  max_http_request_header_size: 64KB
  request_idle: 45m
  timezone: UTC
log:
  level: debug
  access_log: false
database:
  driver: postgres
  url: jdbc:postgresql://db:5432/kubuddy
  user: leaked-db-user
  password: leaked-db-password
  max_open_conns: 20
  max_idle_conns: 5
  max_lifetime: 2h
cache:
  provider: redis
  redis:
    mode: sentinel
    nodes: [sentinel-1:26379, sentinel-2:26379]
    master: mymaster
    password: leaked-redis-password
    db: 3
outbound:
  max_idle_conns_per_host: 7
  max_conns_per_host: 3
  idle_conn_timeout: 40s
  connect_timeout: 5s
  response_header_timeout: 30s
  retry_max: 4
  retry_backoff: 500ms
otel:
  endpoint: collector:4317
  insecure: false
  sample_rate: 0.25
  service_name: kb-test
kubuddy:
  docs:
    enable_swagger: true
  sync:
    deleted_data_ttl_days: 7
  cluster_sync_scopes:
    cluster-1:
      - core/pods
      - apps/deployments
  admin_default_password: leaked-admin-password
helm:
  state_dir: /var/lib/kubuddy/helm
auth:
  accept_access_key: true
nacos:
  addr: leaked-nacos:8848
  username: leaked-nacos-user
  password: leaked-nacos-password
`
	var ov NacosConfig
	if err := yaml.Unmarshal([]byte(raw), &ov); err != nil {
		t.Fatalf("解析 Nacos 全量配置失败: %v", err)
	}
	c.ApplyNacosConfig(&ov)

	if c.Port != 18080 || c.RPCPort != 18091 || c.LogStreamPort != 18095 ||
		c.StaticDir != "/srv/public" || c.MaxHTTPRequestHeaderSize != "64KB" ||
		c.RequestIdle != 45*time.Minute || c.Timezone != "UTC" {
		t.Fatalf("server 段未映射: %+v", c)
	}
	if c.LogLevel != "debug" || c.AccessLogEnabled() {
		t.Fatalf("log 段未映射: level=%q accessLog=%v", c.LogLevel, c.AccessLogEnabled())
	}
	if c.DBDriver != "postgres" || c.DBURL != "jdbc:postgresql://db:5432/kubuddy" ||
		c.DBMaxOpen != 20 || c.DBMaxIdle != 5 || c.DBMaxLife != 2*time.Hour ||
		c.SQLMode != SQLModePostgre {
		t.Fatalf("database 非敏感字段未映射: %+v", c)
	}
	if c.CacheProvider != "redis" || c.RedisMode != "sentinel" || len(c.RedisNodes) != 2 ||
		c.RedisMaster != "mymaster" || c.RedisDB != 3 {
		t.Fatalf("cache 非敏感字段未映射: %+v", c)
	}
	if c.OutboundMaxIdleConnsPerHost != 7 || c.OutboundMaxConnsPerHost != 3 ||
		c.OutboundIdleConnTimeout != 40*time.Second || c.OutboundConnectTimeout != 5*time.Second ||
		c.OutboundResponseHeaderTimeout != 30*time.Second || c.OutboundRetryMax != 4 ||
		c.OutboundRetryBackoff != 500*time.Millisecond {
		t.Fatalf("outbound 段未映射: %+v", c)
	}
	if c.OtelEndpoint != "collector:4317" || c.OtelInsecure || c.OtelSampleRate != 0.25 ||
		c.OtelServiceName != "kb-test" {
		t.Fatalf("otel 段未映射: %+v", c)
	}
	if !c.SwaggerOn || c.SyncDeletedDataTTLDays != 7 ||
		len(c.ClusterSyncScopes) != 1 ||
		!slices.Equal(c.ClusterSyncScopes["cluster-1"].Resources, []string{"core/pods", "apps/deployments"}) ||
		c.HelmStateDir != "/var/lib/kubuddy/helm" || !c.AuthAcceptAccessKeyEnabled() {
		t.Fatalf("kubuddy/helm/auth 段未映射: %+v", c)
	}

	// 远端出现的敏感键必须全部被忽略（类型白名单）。
	if c.DBUser != "local-user" || c.DBPassword != "local-db-secret" ||
		c.RedisPassword != "local-redis-secret" || c.NacosAddr != "local-nacos:8848" ||
		c.NacosUsername != "local-nacos-user" || c.NacosPassword != "local-nacos-secret" ||
		c.AdminDefaultPassword != "local-admin-secret" {
		t.Fatalf("Nacos 远端改写了敏感字段: user=%q dbp=%q redisp=%q nacos=%q/%q/%q admin=%q",
			c.DBUser, c.DBPassword, c.RedisPassword, c.NacosAddr, c.NacosUsername,
			c.NacosPassword, c.AdminDefaultPassword)
	}
}

// TestNacosConfigNestedOverridesLegacy 新分节与旧扁平键同时出现时，新分节优先。
func TestNacosConfigNestedOverridesLegacy(t *testing.T) {
	legacyPort := 8080
	legacyLevel := "info"
	legacyIdle := "15m"
	nestedPort := 8081
	nestedLevel := "debug"
	nestedIdle := 20 * time.Minute
	c := &Config{Port: 9090, LogLevel: "warn", RequestIdle: 30 * time.Minute}
	c.ApplyNacosConfig(&NacosConfig{
		Port:        &legacyPort,
		LogLevel:    &legacyLevel,
		RequestIdle: &legacyIdle,
		Server:      &fileServer{Port: &nestedPort, RequestIdle: &nestedIdle},
		Log:         &fileLog{Level: &nestedLevel},
	})
	if c.Port != 8081 || c.LogLevel != "debug" || c.RequestIdle != 20*time.Minute {
		t.Fatalf("新分节应覆盖旧扁平键: port=%d level=%q idle=%s", c.Port, c.LogLevel, c.RequestIdle)
	}
}

// TestApplyHotNacosConfigAppliesSafeSubset 热更只应用安全字段，不动需重启字段。
func TestApplyHotNacosConfigAppliesSafeSubset(t *testing.T) {
	c := &Config{
		Port: 9090, StaticDir: "./public", LogLevel: "info", AccessLog: "on",
		AuthAcceptAccessKey: "", HelmStateDir: "/old-helm", DBMaxOpen: 50, DBMaxIdle: 10,
		DBURL: "jdbc:mysql://old:3306/kubuddy", CacheProvider: "caffeine",
	}
	level := "debug"
	accessLog := false
	acceptAccessKey := true
	stateDir := "/new-helm"
	maxOpen := 120
	maxIdle := 20
	port := 8080
	dbURL := "jdbc:mysql://new:3306/kubuddy"
	cacheProvider := "redis"
	c.ApplyHotNacosConfig(&NacosConfig{
		Server:   &fileServer{Port: &port},
		Log:      &fileLog{Level: &level, AccessLog: &accessLog},
		Auth:     &fileAuth{AcceptAccessKey: &acceptAccessKey},
		Helm:     &fileHelm{StateDir: &stateDir},
		Database: &InfraDatabase{URL: &dbURL, MaxOpenConns: &maxOpen, MaxIdleConns: &maxIdle},
		Cache:    &NacosCache{Provider: &cacheProvider},
	})
	if c.LogLevel != "debug" || c.AccessLogEnabled() || !c.AuthAcceptAccessKeyEnabled() ||
		c.HelmStateDir != "/new-helm" || c.DBMaxOpen != 120 || c.DBMaxIdle != 20 {
		t.Fatalf("热更安全子集未生效: %+v", c)
	}
	if c.Port != 9090 || c.DBURL != "jdbc:mysql://old:3306/kubuddy" || c.CacheProvider != "caffeine" {
		t.Fatalf("需重启字段不应被热更改写: port=%d url=%q cache=%q", c.Port, c.DBURL, c.CacheProvider)
	}
}

// TestShippedNacosTemplatesParse 仓内模板必须能被 NacosConfig 解析并应用，
// 防止模板键名与类型白名单漂移（模板里写了 host 口径却永远不生效）。
func TestShippedNacosTemplatesParse(t *testing.T) {
	for _, name := range []string{"kubuddy.yaml", "kubuddy-prod.yaml"} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "deploy", "nacos", name))
		if err != nil {
			t.Fatalf("读取 %s 失败: %v", name, err)
		}
		var ov NacosConfig
		if err := yaml.Unmarshal(raw, &ov); err != nil {
			t.Fatalf("解析 %s 失败: %v", name, err)
		}
		c := &Config{}
		c.ApplyNacosConfig(&ov)
		if c.Port != 8080 || c.RPCPort != 9090 || c.LogStreamPort != 19095 ||
			c.LogLevel != "info" || c.DBDriver != "mysql" || c.CacheProvider != "caffeine" ||
			c.OtelServiceName != "kubuddy" || c.SyncDeletedDataTTLDays != 30 {
			t.Fatalf("%s 映射结果异常: port=%d rpc=%d logstream=%d level=%q driver=%q cache=%q otel=%q ttl=%d",
				name, c.Port, c.RPCPort, c.LogStreamPort, c.LogLevel, c.DBDriver,
				c.CacheProvider, c.OtelServiceName, c.SyncDeletedDataTTLDays)
		}
	}
}
