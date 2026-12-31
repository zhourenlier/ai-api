package conf

import (
	"net/netip"
	"strings"
	"time"
)

// MetricsConfig 描述各服务独立内网 /metrics 端口及允许抓取的 IP/CIDR 白名单配置。
type MetricsConfig struct {
	Enabled     *bool    `yaml:"enabled" mapstructure:"enabled"`
	APIAddr     string   `yaml:"api_addr" mapstructure:"api_addr"`
	AdminAddr   string   `yaml:"admin_addr" mapstructure:"admin_addr"`
	CommonAddr  string   `yaml:"common_addr" mapstructure:"common_addr"`
	WorkerAddr  string   `yaml:"worker_addr" mapstructure:"worker_addr"`
	IPWhitelist []string `yaml:"ip_whitelist" mapstructure:"ip_whitelist"`
}

// IsEnabled 返回是否启用独立内网 /metrics 端点，未显式配置时默认开启。
func (c MetricsConfig) IsEnabled() bool {
	return c.Enabled == nil || *c.Enabled
}

// AddrForService 按服务名（api / admin / common / worker）返回对应的独立内网指标监听地址。
func (c MetricsConfig) AddrForService(service string) string {
	switch strings.ToLower(strings.TrimSpace(service)) {
	case "api":
		return strings.TrimSpace(c.APIAddr)
	case "admin":
		return strings.TrimSpace(c.AdminAddr)
	case "common":
		return strings.TrimSpace(c.CommonAddr)
	case "worker":
		return strings.TrimSpace(c.WorkerAddr)
	default:
		return ""
	}
}

// IsIPAllowed 校验抓取 /metrics 的来源 IP 是否命中白名单；白名单为空时默认仅放行回环地址（127.0.0.1 / ::1）。
func (c MetricsConfig) IsIPAllowed(rawIP string) bool {
	addr, err := netip.ParseAddr(strings.TrimSpace(rawIP))
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	if len(c.IPWhitelist) == 0 {
		return addr.IsLoopback()
	}
	for _, entry := range c.IPWhitelist {
		trimmed := strings.TrimSpace(entry)
		if trimmed == "" {
			continue
		}
		if strings.Contains(trimmed, "/") {
			if prefix, parseErr := netip.ParsePrefix(trimmed); parseErr == nil && prefix.Contains(addr) {
				return true
			}
			continue
		}
		if allowed, parseErr := netip.ParseAddr(trimmed); parseErr == nil && allowed.Unmap() == addr {
			return true
		}
	}
	return false
}

// TracingConfig 描述 W3C traceparent 全链路追踪开关与预留的 OTLP 导出端点。
type TracingConfig struct {
	Enabled      *bool  `yaml:"enabled" mapstructure:"enabled"`
	OTLPEndpoint string `yaml:"otlp_endpoint" mapstructure:"otlp_endpoint"`
}

// IsEnabled 返回是否启用 W3C traceparent 透传与日志 trace_id 关联，默认开启。
func (c TracingConfig) IsEnabled() bool {
	return c.Enabled == nil || *c.Enabled
}

// WeComAlertConfig 描述企业微信群机器人 Webhook 告警通道参数。
type WeComAlertConfig struct {
	WebhookURL          string        `yaml:"webhook_url" mapstructure:"webhook_url"`
	Timeout             time.Duration `yaml:"timeout" mapstructure:"timeout"`
	MentionedMobileList []string      `yaml:"mentioned_mobile_list" mapstructure:"mentioned_mobile_list"`
}

// AlertInspectConfig 描述 Worker 内置巡检告警的执行周期与异常阈值。
type AlertInspectConfig struct {
	Interval               time.Duration `yaml:"interval" mapstructure:"interval"`
	OutboxPendingThreshold int           `yaml:"outbox_pending_threshold" mapstructure:"outbox_pending_threshold"`
	SMSFailureThreshold    uint64        `yaml:"sms_failure_threshold" mapstructure:"sms_failure_threshold"`
	DLQThreshold           uint64        `yaml:"dlq_threshold" mapstructure:"dlq_threshold"`
}

// AlertConfig 聚合主动告警通道开关、静默去重窗口、企业微信参数与 Worker 巡检阈值。
type AlertConfig struct {
	Enabled       *bool              `yaml:"enabled" mapstructure:"enabled"`
	Provider      string             `yaml:"provider" mapstructure:"provider"`
	SilenceWindow time.Duration      `yaml:"silence_window" mapstructure:"silence_window"`
	WeCom         WeComAlertConfig   `yaml:"wecom" mapstructure:"wecom"`
	Inspect       AlertInspectConfig `yaml:"inspect" mapstructure:"inspect"`
}

// IsEnabled 返回主动告警总开关是否开启，默认开启。
func (c AlertConfig) IsEnabled() bool {
	return c.Enabled == nil || *c.Enabled
}

// Observability 聚合 Prometheus 指标端点、W3C 链路追踪与企业微信告警配置。
type Observability struct {
	Metrics MetricsConfig `yaml:"metrics" mapstructure:"metrics"`
	Tracing TracingConfig `yaml:"tracing" mapstructure:"tracing"`
	Alert   AlertConfig   `yaml:"alert" mapstructure:"alert"`
}

// applyObservabilityDefaults 为可观测性与告警配置补充安全默认值（指标默认仅监听本机回环地址）。
func applyObservabilityDefaults(cfg *Observability) {
	if cfg == nil {
		return
	}
	if cfg.Metrics.Enabled == nil {
		enabled := true
		cfg.Metrics.Enabled = &enabled
	}
	if strings.TrimSpace(cfg.Metrics.APIAddr) == "" {
		cfg.Metrics.APIAddr = "127.0.0.1:9000"
	}
	if strings.TrimSpace(cfg.Metrics.AdminAddr) == "" {
		cfg.Metrics.AdminAddr = "127.0.0.1:9001"
	}
	if strings.TrimSpace(cfg.Metrics.CommonAddr) == "" {
		cfg.Metrics.CommonAddr = "127.0.0.1:9002"
	}
	if strings.TrimSpace(cfg.Metrics.WorkerAddr) == "" {
		cfg.Metrics.WorkerAddr = "127.0.0.1:9003"
	}
	if cfg.Tracing.Enabled == nil {
		enabled := true
		cfg.Tracing.Enabled = &enabled
	}
	if cfg.Alert.Enabled == nil {
		enabled := true
		cfg.Alert.Enabled = &enabled
	}
	if strings.TrimSpace(cfg.Alert.Provider) == "" {
		cfg.Alert.Provider = "log"
	}
	if cfg.Alert.SilenceWindow <= 0 {
		cfg.Alert.SilenceWindow = 15 * time.Minute
	}
	if cfg.Alert.WeCom.Timeout <= 0 {
		cfg.Alert.WeCom.Timeout = 5 * time.Second
	}
	if cfg.Alert.Inspect.Interval <= 0 {
		cfg.Alert.Inspect.Interval = time.Minute
	}
	if cfg.Alert.Inspect.OutboxPendingThreshold <= 0 {
		cfg.Alert.Inspect.OutboxPendingThreshold = 100
	}
	if cfg.Alert.Inspect.SMSFailureThreshold == 0 {
		cfg.Alert.Inspect.SMSFailureThreshold = 5
	}
	if cfg.Alert.Inspect.DLQThreshold == 0 {
		cfg.Alert.Inspect.DLQThreshold = 1
	}
}
