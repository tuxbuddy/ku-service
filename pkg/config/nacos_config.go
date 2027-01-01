package config

// 本文件承载 Nacos 配置中心接线。
//
// 约定：
//   - 配置中心托管**全量非敏感配置**（结构同 etc/config.yaml 的分节 schema，
//     另兼容旧版 deploy/nacos 模板的扁平键）。
//   - 敏感值（数据库用户/口令、Redis 口令、Nacos 凭据、首次管理员口令）不在
//     NacosConfig 类型里 ⇒ yaml 解码时即使远端写了这些键也不会进入进程。
//   - 启动期远端覆盖本地（env/文件/默认）；运行期只热更安全子集：日志级别、
//     访问日志开关、REST 机器凭据开关、DB 连接池上限、Helm 状态目录。
//     其余字段改了只提示需重启，不就地改写运行值。
//   - 连不上 / 拉取失败 / 解析失败 ⇒ 保留本地配置并 WARN（不阻断启动）。
//   - prod namespace 的 dataId 必须带 -prod 后缀，否则启动 fail-fast。
//
// ⚠ 依赖纪律：根包不直接 import nacos-sdk-go —— SDK 类型经
// github.com/oekit/registry/nacos 的嵌套模块隔离。
import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/oekit/logx"

	nacospkg "github.com/oekit/registry/nacos"
)

const (
	// ConfigDataIDService 是配置中心 dataId 的服务名前缀。
	ConfigDataIDService = "kubuddy"

	// ProdNamespaceID 是生产环境的 Nacos namespace 判定值。
	//
	// ⚠ 判定依据是 **namespace**（平台口径：prod 环境用 prod namespace），
	// 不是「机器名/环境变量」——部署清单里 namespace 与 dataId 是一对，
	// 拿 namespace 判定才能保证「prod namespace 必然配 prod dataId」。
	ProdNamespaceID = "prod"
)

// ResolveConfigDataID 按平台口径推导 dataId：<svc>[-prod].yaml。
//
// 非 prod namespace ⇒ kubuddy.yaml；prod namespace ⇒ kubuddy-prod.yaml。
func ResolveConfigDataID(namespace string) string {
	if namespace == ProdNamespaceID {
		return ConfigDataIDService + "-prod.yaml"
	}
	return ConfigDataIDService + ".yaml"
}

// ValidateConfigDataID prod 强校验。
//
// 非 prod namespace ⇒ 一律放行；prod namespace ⇒ dataId 必须带 **-prod**
// 后缀（允许 .yaml 后缀，也允许裸 <svc>-prod）⇒ 否则返回错误，由调用方
// fail-fast（不静默用 dev dataId 起 prod 实例）。
func ValidateConfigDataID(namespace, dataID string) error {
	if namespace != ProdNamespaceID {
		return nil
	}
	base := strings.TrimSuffix(strings.TrimSpace(dataID), ".yaml")
	if !strings.HasSuffix(base, "-prod") {
		return fmt.Errorf("prod 环境的 dataId 必须是 %s-prod[.yaml] 口径（当前 %q）",
			ConfigDataIDService, dataID)
	}
	return nil
}

// NacosConfig 是允许由 Nacos 配置中心托管的**全量非敏感配置**。
//
// 新 schema 与 etc/config.yaml 的分节一致（server / log / database / cache /
// outbound / otel / kubuddy / helm / auth）；同时保留旧版 deploy/nacos 模板的
// 扁平键（port / log_level / logstream_port / request_idle / redis），两者同时
// 出现时新分节优先。
//
// ⚠ **白名单即安全边界**：本结构体没有 database.user/password、
// cache.redis.password、nacos.*、kubuddy.admin_default_password 等字段 ⇒
// 远端 YAML 即使写了也不会被解析（yaml.v3 忽略未知键），敏感值不可能从配置
// 中心进入进程。Nacos 自身的 bootstrap 地址/凭据只能走本地配置或 env。
//
// ⚠ 字段一律用**指针**：nil = 远端没给这个键；非 nil = 显式覆盖（连 0/false
// 也能表达）。
type NacosConfig struct {
	// 与 etc/config.yaml 同名分节（非敏感字段）。
	Server   *fileServer    `yaml:"server"`
	Log      *fileLog       `yaml:"log"`
	Database *InfraDatabase `yaml:"database"`
	Cache    *NacosCache    `yaml:"cache"`
	Outbound *fileOutbound  `yaml:"outbound"`
	OTel     *fileOTel      `yaml:"otel"`
	Kubuddy  *NacosKubuddy  `yaml:"kubuddy"`
	Helm     *fileHelm      `yaml:"helm"`
	Auth     *fileAuth      `yaml:"auth"`

	// 旧版 deploy/nacos 模板的扁平键（兼容期；新分节优先）。
	Port          *int        `yaml:"port"`
	LogLevel      *string     `yaml:"log_level"`
	LogStreamPort *int        `yaml:"logstream_port"`
	RequestIdle   *string     `yaml:"request_idle"`
	Redis         *InfraRedis `yaml:"redis"`
}

// InfraOverrides 是旧名兼容别名（旧测试/文档仍在用）。
type InfraOverrides = NacosConfig

// InfraDatabase 是 Nacos 可托管的数据库连接参数（不含 user/password）。
type InfraDatabase struct {
	Driver       *string `yaml:"driver"`
	URL          *string `yaml:"url"`
	MaxOpenConns *int    `yaml:"max_open_conns"`
	MaxIdleConns *int    `yaml:"max_idle_conns"`
	MaxLifetime  *string `yaml:"max_lifetime"`
}

// InfraRedis 是 Nacos 可托管的 Redis 连接参数（不含 password）。
type InfraRedis struct {
	Mode   *string   `yaml:"mode"`
	Nodes  *[]string `yaml:"nodes"`
	DB     *int      `yaml:"db"`
	Master *string   `yaml:"master"`
}

// NacosCache 是可托管的缓存配置（不含 Redis 口令）。
type NacosCache struct {
	Provider *string     `yaml:"provider"`
	Redis    *InfraRedis `yaml:"redis"`
}

// NacosKubuddy 是 Kubuddy 自有非敏感配置（不含首次管理员口令）。
type NacosKubuddy struct {
	Docs *fileDocs `yaml:"docs"`
	Sync *fileSync `yaml:"sync"`
	// ClusterSyncScopes 是原生 YAML 映射（集群 UID → live 或资源列表），
	// 不再接受内嵌 JSON 字符串。
	ClusterSyncScopes *ClusterSyncScopes `yaml:"cluster_sync_scopes"`
}

// ConfigDataID 返回配置中心 dataId（显式配置优先，否则按 namespace 推导）。
func (c *Config) ConfigDataID() string {
	if c.NacosDataId != "" {
		return c.NacosDataId
	}
	return ResolveConfigDataID(c.NacosNamespaceID)
}

// NacosConfigBootstrap 组装**配置中心**的 Bootstrap（含 dataId）。
//
// ok=false ⇒ 未启用（NacosAddr 为空）⇒ 调用方不要连 Nacos（本地开发零副作用）。
func (c *Config) NacosConfigBootstrap() (nacospkg.Bootstrap, bool) {
	b, ok := c.NacosBootstrap()
	if !ok {
		return nacospkg.Bootstrap{}, false
	}
	b.DataId = c.ConfigDataID()
	return b, true
}

// ApplyNacosConfig 把远端非敏感配置应用到本地配置（启动期）。
//
// 旧扁平键先应用，新分节后应用（新分节优先）。
func (c *Config) ApplyNacosConfig(o *NacosConfig) {
	if c == nil || o == nil {
		return
	}

	// 1) 旧版 deploy/nacos 扁平键（兼容期）。
	if o.Port != nil && *o.Port > 0 {
		c.Port = *o.Port
	}
	if o.LogLevel != nil && strings.TrimSpace(*o.LogLevel) != "" {
		c.LogLevel = strings.TrimSpace(*o.LogLevel)
	}
	if o.LogStreamPort != nil && *o.LogStreamPort > 0 {
		c.LogStreamPort = *o.LogStreamPort
	}
	if o.RequestIdle != nil {
		if d, err := time.ParseDuration(strings.TrimSpace(*o.RequestIdle)); err == nil && d > 0 {
			c.RequestIdle = d
		} else {
			logx.Warn("Nacos 远端 request_idle 非法，保留本地值", "value", *o.RequestIdle, "err", err)
		}
	}
	if o.Redis != nil {
		applyInfraRedis(c, o.Redis)
	}
	if o.Database != nil {
		applyInfraDatabase(c, o.Database)
	}

	// 2) 新版分节 schema（与 etc/config.yaml 一致；同名字段覆盖扁平键）。
	fc := &fileConfig{
		Server:   o.Server,
		Log:      o.Log,
		Outbound: o.Outbound,
		OTel:     o.OTel,
		Helm:     o.Helm,
		Auth:     o.Auth,
	}
	fc.applyTo(c)
	if o.Cache != nil {
		if o.Cache.Provider != nil {
			c.CacheProvider = *o.Cache.Provider
		}
		if o.Cache.Redis != nil {
			applyInfraRedis(c, o.Cache.Redis)
		}
	}
	if o.Kubuddy != nil {
		if o.Kubuddy.Docs != nil && o.Kubuddy.Docs.EnableSwagger != nil {
			c.SwaggerOn = *o.Kubuddy.Docs.EnableSwagger
		}
		if o.Kubuddy.Sync != nil && o.Kubuddy.Sync.DeletedDataTTLDays != nil {
			c.SyncDeletedDataTTLDays = *o.Kubuddy.Sync.DeletedDataTTLDays
		}
		if o.Kubuddy.ClusterSyncScopes != nil {
			c.ClusterSyncScopes = *o.Kubuddy.ClusterSyncScopes
		}
	}

	// #98：远端可能把 database.url 从 MySQL 改成 postgresql/opengauss（或反之）。
	// 覆盖后必须重算 SQLMode；normalize 幂等。
	c.normalize()
}

// ApplyInfraOverrides 是 ApplyNacosConfig 的兼容入口（旧调用方/测试）。
func (c *Config) ApplyInfraOverrides(o *NacosConfig) {
	c.ApplyNacosConfig(o)
}

// ApplyHotNacosConfig 只应用**可热更**的子集。
//
// 可热更：日志级别、访问日志开关、REST 机器凭据开关、DB 连接池上限、
// Helm 状态目录。其余字段（端口、监听、时区、DSN/驱动、缓存、OTel、
// Swagger、同步 TTL 等）改了只记录需要重启，不静默改写运行值。
func (c *Config) ApplyHotNacosConfig(o *NacosConfig) {
	if c == nil || o == nil {
		return
	}
	if lv := o.effectiveLogLevel(); lv != nil && strings.TrimSpace(*lv) != "" {
		c.LogLevel = strings.TrimSpace(*lv)
	}
	if o.Log != nil && o.Log.AccessLog != nil {
		c.AccessLog = toggleFromBool(*o.Log.AccessLog)
	}
	if o.Auth != nil && o.Auth.AcceptAccessKey != nil {
		c.AuthAcceptAccessKey = toggleFromBool(*o.Auth.AcceptAccessKey)
	}
	if o.Helm != nil && o.Helm.StateDir != nil {
		c.HelmStateDir = *o.Helm.StateDir
	}
	if o.Database != nil {
		if o.Database.MaxOpenConns != nil && *o.Database.MaxOpenConns > 0 {
			c.DBMaxOpen = *o.Database.MaxOpenConns
		}
		if o.Database.MaxIdleConns != nil && *o.Database.MaxIdleConns >= 0 {
			c.DBMaxIdle = *o.Database.MaxIdleConns
		}
	}

	// 其余字段（需重启）不写入运行配置，只提示运维。用完整应用后的副本
	// 比较当前值，覆盖所有非热更字段，避免逐个字段漏判。
	probe := *c
	probe.ApplyNacosConfig(o)
	if !reflect.DeepEqual(&probe, c) {
		logx.Warn("Nacos 远端修改了需重启生效的配置，当前实例暂不应用",
			"dataId", c.ConfigDataID())
	}
}

// ApplyHotOverrides 是 ApplyHotNacosConfig 的兼容入口（旧调用方/测试）。
func (c *Config) ApplyHotOverrides(o *NacosConfig) {
	c.ApplyHotNacosConfig(o)
}

// effectiveLogLevel 返回生效的日志级别（新分节优先于旧扁平键）。
func (o *NacosConfig) effectiveLogLevel() *string {
	if o.Log != nil && o.Log.Level != nil {
		return o.Log.Level
	}
	return o.LogLevel
}

func applyInfraDatabase(c *Config, d *InfraDatabase) {
	if d == nil {
		return
	}
	if d.Driver != nil && strings.TrimSpace(*d.Driver) != "" {
		c.DBDriver = strings.TrimSpace(*d.Driver)
	}
	if d.URL != nil && strings.TrimSpace(*d.URL) != "" {
		c.DBURL = strings.TrimSpace(*d.URL)
	}
	if d.MaxOpenConns != nil && *d.MaxOpenConns > 0 {
		c.DBMaxOpen = *d.MaxOpenConns
	}
	if d.MaxIdleConns != nil && *d.MaxIdleConns >= 0 {
		c.DBMaxIdle = *d.MaxIdleConns
	}
	if d.MaxLifetime != nil {
		if dur, err := time.ParseDuration(strings.TrimSpace(*d.MaxLifetime)); err == nil && dur > 0 {
			c.DBMaxLife = dur
		} else {
			logx.Warn("Nacos 远端 database.max_lifetime 非法，保留本地值",
				"value", *d.MaxLifetime, "err", err)
		}
	}
}

func applyInfraRedis(c *Config, r *InfraRedis) {
	if r == nil {
		return
	}
	if r.Mode != nil && strings.TrimSpace(*r.Mode) != "" {
		c.RedisMode = strings.TrimSpace(*r.Mode)
	}
	if r.Nodes != nil && len(*r.Nodes) > 0 {
		c.RedisNodes = append([]string(nil), (*r.Nodes)...)
	}
	if r.DB != nil && *r.DB >= 0 {
		c.RedisDB = *r.DB
	}
	if r.Master != nil && strings.TrimSpace(*r.Master) != "" {
		c.RedisMaster = strings.TrimSpace(*r.Master)
	}
}

// StartNacosConfig 接入 Nacos 配置中心。
//
// 语义：
//   - 启动期：拉取 dataId → 合并进本地配置（全量非敏感字段）；
//   - 运行期：监听变更 → 热更可热更子集（见 ApplyHotNacosConfig）；
//   - 失败（连不上 / 拉取失败 / 解析失败）⇒ **保留本地配置**并 WARN（回落本地，
//     不阻断启动）；
//   - prod 的 dataId 口径不合规 ⇒ **返回错误**，由调用方 fail-fast。
//
// hotApply 是热更后的回调（收到**已应用可热更子集**的配置）；nil = 不回调。
//
// 返回值：远端配置是否在启动期生效（false = 用本地配置启动）。
func StartNacosConfig(ctx context.Context, c *Config, hotApply func(*Config)) (bool, error) {
	b, ok := c.NacosConfigBootstrap()
	if !ok {
		// 未配置 NACOS_ADDR ⇒ 零副作用（不连 Nacos、不拉配置、不监听）。
		return false, nil
	}
	if err := ValidateConfigDataID(c.NacosNamespaceID, b.DataId); err != nil {
		return false, err
	}
	client, err := nacospkg.NewConfigClient(b)
	if err != nil {
		logx.Warn("Nacos 配置中心客户端创建失败，回落本地配置", "dataId", b.DataId, "err", err)
		return false, nil
	}
	var ov NacosConfig
	if err := nacospkg.LoadAndMerge(ctx, client, b, &ov); err != nil {
		logx.Warn("Nacos 配置拉取失败，回落本地配置", "dataId", b.DataId, "err", err)
		return false, nil
	}
	c.ApplyNacosConfig(&ov)

	// 热更监听：注册失败只告警（启动期配置已生效，不因监听挂不上而白跑）。
	if err := nacospkg.ListenCtx(ctx, client, b, &ov, func(next *NacosConfig) {
		c.ApplyHotOverrides(next)
		if hotApply != nil {
			hotApply(c)
		}
	}); err != nil {
		logx.Warn("Nacos 配置热更监听注册失败（启动期配置仍生效）", "dataId", b.DataId, "err", err)
	}
	return true, nil
}
