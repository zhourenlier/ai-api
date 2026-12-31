// Package conf 负责加载和校验全服务共享的配置对象。
package conf

import (
	"flag"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"time"
	_ "time/tzdata"

	"github.com/google/wire"
	"github.com/spf13/viper"
)

// Http 描述单个 HTTP 服务的监听地址、运行模式与可信反向代理网段。
type Http struct {
	Host           string   `yaml:"host" mapstructure:"host"`
	Port           uint64   `yaml:"port" mapstructure:"port"`
	Mode           string   `yaml:"mode" mapstructure:"mode"`
	TrustedProxies []string `yaml:"trusted_proxies" mapstructure:"trusted_proxies"`
}

// Server 描述当前服务进程的基础运行配置。
type Server struct {
	Http    Http   `yaml:"http" mapstructure:"http"`
	Env     string `yaml:"env" mapstructure:"env"`
	Service string `yaml:"service" mapstructure:"service"`
}

// Address 组合 HTTP 服务的监听主机与端口字符串。
func (s Server) Address() string {
	return net.JoinHostPort(s.Http.Host, fmt.Sprintf("%d", s.Http.Port))
}

// Admin 描述管理端 HTTP 服务的监听配置。
type Admin struct {
	Http Http `yaml:"http" mapstructure:"http"`
}

// Common 描述公共网关与支付页 HTTP 服务的监听配置。
type Common struct {
	Http Http `yaml:"http" mapstructure:"http"`
}

// Other 描述跨域白名单等扩展配置项。
type Other struct {
	AllowOrigins []string `yaml:"allow_origins" mapstructure:"allow_origins"`
}

// Redis 描述缓存与分布式锁使用的 Redis 连接与超时配置。
type Redis struct {
	Addr         string        `yaml:"addr" mapstructure:"addr"`
	Password     string        `yaml:"password" mapstructure:"password"`
	Prefix       string        `yaml:"prefix" mapstructure:"prefix"`
	DB           int           `yaml:"db" mapstructure:"db"`
	ReadTimeout  time.Duration `yaml:"read_timeout" mapstructure:"read_timeout"`
	WriteTimeout time.Duration `yaml:"write_timeout" mapstructure:"write_timeout"`
}

// Database 描述单个 PostgreSQL 数据源驱动与连接串。
type Database struct {
	Driver string `yaml:"driver" mapstructure:"driver"`
	Source string `yaml:"source" mapstructure:"source"`
}

// Data 聚合统一数据库前缀、主库、多产品子库及 Redis 的数据源配置。
type Data struct {
	DBPrefix  string              `yaml:"db_prefix" mapstructure:"db_prefix"`
	Database  Database            `yaml:"database" mapstructure:"database"`
	Databases map[string]Database `yaml:"databases" mapstructure:"databases"`
	Product   ProductData         `yaml:"product" mapstructure:"product"`
	Redis     Redis               `yaml:"redis" mapstructure:"redis"`
}

// EffectiveDBPrefix 返回生效的统一数据库前缀，未配置时默认为 project_。
func (d Data) EffectiveDBPrefix() string {
	if d.DBPrefix != "" {
		return d.DBPrefix
	}
	return "project_"
}

// MasterDBName 按统一数据库前缀派生主库数据库名（如 project_master）。
func (d Data) MasterDBName() string {
	return d.EffectiveDBPrefix() + "master"
}

// DefaultDatabase 返回主库连接配置，优先读取 databases.default，缺省回退到 database；若连接串含 {db} 则自动替换为主库名。
func (d Data) DefaultDatabase() Database {
	db := d.Database
	if candidate, ok := d.Databases["default"]; ok && candidate.Driver != "" && candidate.Source != "" {
		db = candidate
	}
	if strings.Contains(db.Source, "{db}") {
		db.Source = strings.ReplaceAll(db.Source, "{db}", d.MasterDBName())
	}
	return db
}

// QueueConfig 描述单个工作队列的消费并发与重试参数。
type QueueConfig struct {
	QoS         int           `yaml:"qos" mapstructure:"qos"`
	Consumers   int           `yaml:"consumers" mapstructure:"consumers"`
	RetryTTL    time.Duration `yaml:"retry_ttl" mapstructure:"retry_ttl"`
	MaxAttempts int           `yaml:"max_attempts" mapstructure:"max_attempts"`
}

// RabbitMQQueues 聚合平台队列、产品共用队列、独立短信/邮件队列与独立积分队列的参数。
type RabbitMQQueues struct {
	Platform QueueConfig `yaml:"platform" mapstructure:"platform"`
	Product  QueueConfig `yaml:"product" mapstructure:"product"`
	SMS      QueueConfig `yaml:"sms" mapstructure:"sms"`
	Email    QueueConfig `yaml:"email" mapstructure:"email"`
	Points   QueueConfig `yaml:"points" mapstructure:"points"`
}

// RabbitMQ 描述 RabbitMQ 连接地址、前缀、延迟交换机开关与队列参数。
type RabbitMQ struct {
	Source                 string         `yaml:"source" mapstructure:"source"`
	Prefix                 string         `yaml:"prefix" mapstructure:"prefix"`
	DelayedExchangeEnabled bool           `yaml:"delayed_exchange_enabled" mapstructure:"delayed_exchange_enabled"`
	Queues                 RabbitMQQueues `yaml:"queues" mapstructure:"queues"`
}

// OutboxPurge 描述主库 Outbox 每周定时清理配置。
type OutboxPurge struct {
	Enabled       bool   `yaml:"enabled" mapstructure:"enabled"`
	Weekday       int    `yaml:"weekday" mapstructure:"weekday"`
	Time          string `yaml:"time" mapstructure:"time"`
	RetentionDays int    `yaml:"retention_days" mapstructure:"retention_days"`
	BatchSize     int    `yaml:"batch_size" mapstructure:"batch_size"`
}

// Outbox 描述主库失败兜底 Outbox 的补发与清理配置。
type Outbox struct {
	RelayEnabled bool          `yaml:"relay_enabled" mapstructure:"relay_enabled"`
	PollInterval time.Duration `yaml:"poll_interval" mapstructure:"poll_interval"`
	BatchSize    int           `yaml:"batch_size" mapstructure:"batch_size"`
	MaxAttempts  int           `yaml:"max_attempts" mapstructure:"max_attempts"`
	Purge        OutboxPurge   `yaml:"purge" mapstructure:"purge"`
}

// JwtAuth 描述管理员与用户端共享的 JWT 签发密钥与默认有效期。
type JwtAuth struct {
	Key           string        `yaml:"key" mapstructure:"key"`
	ExpireTimeout time.Duration `yaml:"expire_timeout" mapstructure:"expire_timeout"`
}

// UserToken 描述客户端用户双 Token 主动刷新的有效期、宽限期与会话最长寿命配置。
type UserToken struct {
	AccessTTL          time.Duration `yaml:"access_ttl" mapstructure:"access_ttl"`
	RefreshTTL         time.Duration `yaml:"refresh_ttl" mapstructure:"refresh_ttl"`
	RefreshGrace       time.Duration `yaml:"refresh_grace" mapstructure:"refresh_grace"`
	SessionMaxLifetime time.Duration `yaml:"session_max_lifetime" mapstructure:"session_max_lifetime"`
}

// HousekeepingTaskToggle 描述单个清理任务的独立开关与保留天数配置。
type HousekeepingTaskToggle struct {
	Enabled       *bool `yaml:"enabled" mapstructure:"enabled"`
	RetentionDays int   `yaml:"retention_days" mapstructure:"retention_days"`
}

// IsEnabled 返回清理任务是否开启，未显式配置时默认为开启。
func (t HousekeepingTaskToggle) IsEnabled() bool {
	return t.Enabled == nil || *t.Enabled
}

// AuditLogPurgeTask 描述管理端操作日志与登录日志的独立保留期清理配置。
type AuditLogPurgeTask struct {
	Enabled       *bool `yaml:"enabled" mapstructure:"enabled"`
	OperationDays int   `yaml:"operation_days" mapstructure:"operation_days"`
	LoginDays     int   `yaml:"login_days" mapstructure:"login_days"`
}

// IsEnabled 返回审计日志清理任务是否开启，未显式配置时默认为开启。
func (t AuditLogPurgeTask) IsEnabled() bool {
	return t.Enabled == nil || *t.Enabled
}

// LogPartitionTask 描述产品子库按月日志分区预建任务的独立开关与提前预建月数配置。
type LogPartitionTask struct {
	Enabled     *bool `yaml:"enabled" mapstructure:"enabled"`
	AheadMonths int   `yaml:"ahead_months" mapstructure:"ahead_months"`
}

// IsEnabled 返回日志分区预建任务是否开启，未显式配置时默认为开启。
func (t LogPartitionTask) IsEnabled() bool {
	return t.Enabled == nil || *t.Enabled
}

// PointHistoryPurgeTask 描述积分历史终态操作单与死批次清理以及超时预冻结自动释放任务配置。
type PointHistoryPurgeTask struct {
	Enabled            *bool `yaml:"enabled" mapstructure:"enabled"`
	RetentionDays      int   `yaml:"retention_days" mapstructure:"retention_days"`
	FreezeTimeoutHours int   `yaml:"freeze_timeout_hours" mapstructure:"freeze_timeout_hours"`
}

// IsEnabled 返回积分历史与僵尸冻结清理任务是否开启，未显式配置时默认为开启。
func (t PointHistoryPurgeTask) IsEnabled() bool {
	return t.Enabled == nil || *t.Enabled
}

// HousekeepingTasks 聚合公共清理服务下全部可独立启停的清理与分区维护任务配置。
type HousekeepingTasks struct {
	LogPartitions     LogPartitionTask       `yaml:"log_partitions" mapstructure:"log_partitions"`
	OutboxSent        HousekeepingTaskToggle `yaml:"outbox_sent" mapstructure:"outbox_sent"`
	SourceAnalytics   HousekeepingTaskToggle `yaml:"source_analytics" mapstructure:"source_analytics"`
	AdminAuditLogs    AuditLogPurgeTask      `yaml:"admin_audit_logs" mapstructure:"admin_audit_logs"`
	UserSessions      HousekeepingTaskToggle `yaml:"user_sessions" mapstructure:"user_sessions"`
	TempOrders        HousekeepingTaskToggle `yaml:"temp_orders" mapstructure:"temp_orders"`
	PointExpiration   HousekeepingTaskToggle `yaml:"point_expiration" mapstructure:"point_expiration"`
	PointHistory      PointHistoryPurgeTask  `yaml:"point_history" mapstructure:"point_history"`
	ProcessedMessages HousekeepingTaskToggle `yaml:"processed_messages" mapstructure:"processed_messages"`
	SMSSendLogs       HousekeepingTaskToggle `yaml:"sms_send_logs" mapstructure:"sms_send_logs"`
}

// Housekeeping 描述 Worker 公共串行定时清理服务的调度周期与任务配置。
type Housekeeping struct {
	Enabled   *bool             `yaml:"enabled" mapstructure:"enabled"`
	Daily     bool              `yaml:"daily" mapstructure:"daily"`
	Weekday   int               `yaml:"weekday" mapstructure:"weekday"`
	Time      string            `yaml:"time" mapstructure:"time"`
	BatchSize int               `yaml:"batch_size" mapstructure:"batch_size"`
	Tasks     HousekeepingTasks `yaml:"tasks" mapstructure:"tasks"`
}

// IsEnabled 返回公共清理服务总开关是否开启。
func (h Housekeeping) IsEnabled() bool {
	return h.Enabled != nil && *h.Enabled
}

// Worker 描述异步消费进程启停、默认重试上限与公共定时清理配置。
type Worker struct {
	Enabled      bool         `yaml:"enabled" mapstructure:"enabled"`
	MaxAttempts  int          `yaml:"max_attempts" mapstructure:"max_attempts"`
	Housekeeping Housekeeping `yaml:"housekeeping" mapstructure:"housekeeping"`
}

// Analytics 描述推广渠道与事件统计使用的时区及可选事件延迟投递配置。
type Analytics struct {
	Timezone    string                   `yaml:"timezone" mapstructure:"timezone"`
	EventDelays map[string]time.Duration `yaml:"event_delays" mapstructure:"event_delays"`
}

// EventDelayByKey 按事件语义名（如 online）或整数枚举值查询配置的延迟投递时长，未配置或非正值返回 0。
func (a Analytics) EventDelayByKey(eventName string, eventType int) time.Duration {
	if len(a.EventDelays) == 0 {
		return 0
	}
	if name := strings.ToLower(strings.TrimSpace(eventName)); name != "" {
		if d, ok := a.EventDelays[name]; ok && d > 0 {
			return d
		}
	}
	if eventType > 0 {
		if d, ok := a.EventDelays[fmt.Sprintf("%d", eventType)]; ok && d > 0 {
			return d
		}
	}
	return 0
}

// Location 解析并返回统计业务使用的时区对象，缺省或无效时回退至 Asia/Shanghai。
func (a Analytics) Location() *time.Location {
	tz := strings.TrimSpace(a.Timezone)
	if tz == "" {
		tz = "Asia/Shanghai"
	}
	if loc, err := time.LoadLocation(tz); err == nil && loc != nil {
		return loc
	}
	return time.FixedZone("Asia/Shanghai", 8*3600)
}

// Payment 描述仅开发/联调环境使用的支付网关扩展配置（生产环境自动忽略测试地址覆盖）。
type Payment struct {
	WechatAPIBase string `yaml:"wechat_api_base" mapstructure:"wechat_api_base"`
}

// EffectiveWechatAPIBase 返回生效的微信 APIv3 网关根地址覆盖；生产环境始终返回空串使用官方域名。
func (p Payment) EffectiveWechatAPIBase(env string) string {
	normalized := strings.ToLower(strings.TrimSpace(env))
	if normalized == "prod" || normalized == "production" {
		return ""
	}
	return strings.TrimRight(strings.TrimSpace(p.WechatAPIBase), "/")
}

// Configs 为全服务统一配置根对象。
type Configs struct {
	Server        Server            `yaml:"server" mapstructure:"server"`
	Admin         Admin             `yaml:"admin" mapstructure:"admin"`
	Common        Common            `yaml:"common" mapstructure:"common"`
	Payment       Payment           `yaml:"payment" mapstructure:"payment"`
	Data          Data              `yaml:"data" mapstructure:"data"`
	RabbitMQ      RabbitMQ          `yaml:"rabbitmq" mapstructure:"rabbitmq"`
	Outbox        Outbox            `yaml:"outbox" mapstructure:"outbox"`
	Other         Other             `yaml:"other" mapstructure:"other"`
	JwtAuth       JwtAuth           `yaml:"jwt_auth" mapstructure:"jwt_auth"`
	UserToken     UserToken         `yaml:"user_token" mapstructure:"user_token"`
	InternalAuth  InternalAuth      `yaml:"internal_auth" mapstructure:"internal_auth"`
	Crypto        Crypto            `yaml:"crypto" mapstructure:"crypto"`
	Worker        Worker            `yaml:"worker" mapstructure:"worker"`
	Analytics     Analytics         `yaml:"analytics" mapstructure:"analytics"`
	SMS           SMS               `yaml:"sms" mapstructure:"sms"`
	Email         Email             `yaml:"email" mapstructure:"email"`
	Captcha       Captcha           `yaml:"captcha" mapstructure:"captcha"`
	OAuth         OAuth             `yaml:"oauth" mapstructure:"oauth"`
	URLVars       map[string]string `yaml:"url_vars" mapstructure:"url_vars"`
	Storage       Storage           `yaml:"storage" mapstructure:"storage"`
	Aliyun        Aliyun            `yaml:"aliyun" mapstructure:"aliyun"`
	Volcengine    Volcengine        `yaml:"volcengine" mapstructure:"volcengine"`
	RateLimit     RateLimit         `yaml:"ratelimit" mapstructure:"ratelimit"`
	AdminSecurity AdminSecurity     `yaml:"admin_security" mapstructure:"admin_security"`
	Observability Observability     `yaml:"observability" mapstructure:"observability"`
}

var configPath string
var flagOnce sync.Once

// initFlag 注册一次命令行配置文件路径参数，避免重复注册冲突。
func initFlag() {
	flagOnce.Do(func() { flag.StringVar(&configPath, "config", "", "配置文件路径") })
}

// NewConfig 按 -config 参数、CONFIG_FILE 环境变量或默认路径加载配置并填充安全默认值。
func NewConfig() *Configs {
	initFlag()
	if !flag.Parsed() {
		flag.Parse()
	}
	fileName := configPath
	if fileName == "" {
		fileName = os.Getenv("CONFIG_FILE")
	}
	if fileName == "" {
		fileName = "deploy/configs/config.yaml"
	}
	v := viper.New()
	v.SetConfigType("yaml")
	v.SetConfigFile(fileName)
	if err := v.ReadInConfig(); err != nil {
		panic(fmt.Errorf("read config %q: %w", fileName, err))
	}
	config := new(Configs)
	if err := v.Unmarshal(config); err != nil {
		panic(fmt.Errorf("unmarshal config: %w", err))
	}
	applyDefaults(config)
	return config
}

// applyRabbitMQDefaults 为 RabbitMQ 交换机前缀及各工作队列补充默认消费与重试参数。
func applyRabbitMQDefaults(config *Configs) {
	if config.RabbitMQ.Prefix == "" {
		config.RabbitMQ.Prefix = "project"
	}
	if config.RabbitMQ.Queues.Platform.QoS <= 0 {
		config.RabbitMQ.Queues.Platform.QoS = 1
	}
	if config.RabbitMQ.Queues.Platform.Consumers <= 0 {
		config.RabbitMQ.Queues.Platform.Consumers = 1
	}
	if config.RabbitMQ.Queues.Platform.RetryTTL <= 0 {
		config.RabbitMQ.Queues.Platform.RetryTTL = 60 * time.Second
	}
	if config.RabbitMQ.Queues.Platform.MaxAttempts <= 0 {
		config.RabbitMQ.Queues.Platform.MaxAttempts = 10
	}
	if config.RabbitMQ.Queues.Product.QoS <= 0 {
		config.RabbitMQ.Queues.Product.QoS = 10
	}
	if config.RabbitMQ.Queues.Product.Consumers <= 0 {
		config.RabbitMQ.Queues.Product.Consumers = 4
	}
	if config.RabbitMQ.Queues.Product.RetryTTL <= 0 {
		config.RabbitMQ.Queues.Product.RetryTTL = 30 * time.Second
	}
	if config.RabbitMQ.Queues.Product.MaxAttempts <= 0 {
		config.RabbitMQ.Queues.Product.MaxAttempts = 5
	}
	if config.RabbitMQ.Queues.SMS.QoS <= 0 {
		config.RabbitMQ.Queues.SMS.QoS = 10
	}
	if config.RabbitMQ.Queues.SMS.Consumers <= 0 {
		config.RabbitMQ.Queues.SMS.Consumers = 2
	}
	if config.RabbitMQ.Queues.SMS.RetryTTL <= 0 {
		config.RabbitMQ.Queues.SMS.RetryTTL = 15 * time.Second
	}
	if config.RabbitMQ.Queues.SMS.MaxAttempts <= 0 {
		config.RabbitMQ.Queues.SMS.MaxAttempts = 3
	}
	if config.RabbitMQ.Queues.Email.QoS <= 0 {
		config.RabbitMQ.Queues.Email.QoS = 10
	}
	if config.RabbitMQ.Queues.Email.Consumers <= 0 {
		config.RabbitMQ.Queues.Email.Consumers = 2
	}
	if config.RabbitMQ.Queues.Email.RetryTTL <= 0 {
		config.RabbitMQ.Queues.Email.RetryTTL = 15 * time.Second
	}
	if config.RabbitMQ.Queues.Email.MaxAttempts <= 0 {
		config.RabbitMQ.Queues.Email.MaxAttempts = 3
	}
}

// applyDefaults 为未显式填写的服务、队列、产品库及 Outbox 配置补充安全默认值。
func applyDefaults(config *Configs) {
	if config.Server.Http.Host == "" {
		config.Server.Http.Host = "0.0.0.0"
	}
	if config.Common.Http.Host == "" {
		config.Common.Http.Host = "127.0.0.1"
	}
	if config.Common.Http.Port == 0 {
		config.Common.Http.Port = 8002
	}
	if config.Common.Http.Mode == "" {
		config.Common.Http.Mode = config.Server.Http.Mode
	}
	if config.Worker.MaxAttempts <= 0 {
		config.Worker.MaxAttempts = 3
	}
	if config.UserToken.AccessTTL <= 0 {
		config.UserToken.AccessTTL = 2 * time.Hour
	}
	if config.UserToken.RefreshTTL <= 0 {
		config.UserToken.RefreshTTL = 30 * 24 * time.Hour
	}
	if config.UserToken.RefreshGrace <= 0 {
		config.UserToken.RefreshGrace = 10 * time.Minute
	}
	if config.Worker.Housekeeping.Tasks.UserSessions.RetentionDays <= 0 {
		config.Worker.Housekeeping.Tasks.UserSessions.RetentionDays = 180
	}
	applyRabbitMQDefaults(config)
	if config.Outbox.PollInterval <= 0 {
		config.Outbox.PollInterval = 2 * time.Second
	}
	if config.Outbox.BatchSize <= 0 {
		config.Outbox.BatchSize = 100
	}
	if config.Outbox.MaxAttempts <= 0 {
		config.Outbox.MaxAttempts = 20
	}
	if config.Outbox.Purge.Weekday < 0 || config.Outbox.Purge.Weekday > 6 {
		config.Outbox.Purge.Weekday = 1
	}
	if config.Outbox.Purge.Time == "" {
		config.Outbox.Purge.Time = "03:00"
	}
	if config.Outbox.Purge.RetentionDays <= 0 {
		config.Outbox.Purge.RetentionDays = 7
	}
	if config.Outbox.Purge.BatchSize <= 0 {
		config.Outbox.Purge.BatchSize = 1000
	}
	if config.Data.DBPrefix == "" {
		config.Data.DBPrefix = "project_"
	}
	if config.Data.Product.DBPrefix == "" {
		config.Data.Product.DBPrefix = config.Data.DBPrefix
	}
	if config.Data.Redis.Prefix == "" {
		config.Data.Redis.Prefix = "project"
	}
	if config.Data.Redis.ReadTimeout <= 0 {
		config.Data.Redis.ReadTimeout = 200 * time.Millisecond
	}
	if config.Data.Redis.WriteTimeout <= 0 {
		config.Data.Redis.WriteTimeout = 200 * time.Millisecond
	}
	if config.Analytics.Timezone == "" {
		config.Analytics.Timezone = "Asia/Shanghai"
	}
	applyHousekeepingDefaults(config)
	applyProductDefaults(&config.Data.Product)
	applySecurityDefaults(config)
	applySMSDefaults(&config.SMS)
	applyEmailDefaults(&config.Email)
	applyCaptchaDefaults(&config.Captcha)
	applyOAuthDefaults(&config.OAuth)
	applyStorageAndCloudDefaults(config)
	applyRateLimitDefaults(&config.RateLimit)
	applyAdminSecurityDefaults(&config.AdminSecurity)
	applyObservabilityDefaults(&config.Observability)
}

// applyHousekeepingDefaults 填充公共清理服务默认值，并向后兼容旧 outbox.purge 配置项。
func applyHousekeepingDefaults(config *Configs) {
	hk := &config.Worker.Housekeeping
	if hk.Enabled == nil {
		legacyEnabled := config.Outbox.Purge.Enabled
		hk.Enabled = &legacyEnabled
	}
	if hk.Weekday < 0 || hk.Weekday > 6 {
		hk.Weekday = config.Outbox.Purge.Weekday
	}
	if hk.Time == "" {
		hk.Time = config.Outbox.Purge.Time
	}
	if hk.Time == "" {
		hk.Time = "03:00"
	}
	if hk.BatchSize <= 0 {
		hk.BatchSize = config.Outbox.Purge.BatchSize
	}
	if hk.BatchSize <= 0 {
		hk.BatchSize = 1000
	}
	if hk.Tasks.OutboxSent.RetentionDays <= 0 {
		hk.Tasks.OutboxSent.RetentionDays = config.Outbox.Purge.RetentionDays
		if hk.Tasks.OutboxSent.RetentionDays <= 0 {
			hk.Tasks.OutboxSent.RetentionDays = 7
		}
	}
	if hk.Tasks.SourceAnalytics.RetentionDays <= 0 {
		hk.Tasks.SourceAnalytics.RetentionDays = 90
	}
	if hk.Tasks.AdminAuditLogs.OperationDays <= 0 {
		hk.Tasks.AdminAuditLogs.OperationDays = 365
	}
	if hk.Tasks.AdminAuditLogs.LoginDays <= 0 {
		hk.Tasks.AdminAuditLogs.LoginDays = 180
	}
	if hk.Tasks.PointHistory.RetentionDays <= 0 {
		hk.Tasks.PointHistory.RetentionDays = 180
	}
	if hk.Tasks.PointHistory.FreezeTimeoutHours <= 0 {
		hk.Tasks.PointHistory.FreezeTimeoutHours = 24
	}
	if hk.Tasks.SMSSendLogs.RetentionDays <= 0 {
		hk.Tasks.SMSSendLogs.RetentionDays = 90
	}
}

// ProviderConfSet 聚合配置加载器供 Wire 注入使用。
var ProviderConfSet = wire.NewSet(NewConfig)
