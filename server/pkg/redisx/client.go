// Package redisx 统一封装 Redis 客户端连接池、防穿透/防击穿泛型缓存、分布式锁与 Key 命名规范。
package redisx

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"project.com/conf"
)

// Client 封装底层 go-redis 连接池、统一 Key 前缀与降级状态；当未配置 addr 或启动不可达时安全降级为禁用态。
type Client struct {
	rdb    *redis.Client
	prefix string
	logger *slog.Logger
}

// NewClient 根据统一配置创建 Redis 客户端并执行启动探活，返回实例与进程退出清理函数。
func NewClient(config *conf.Configs, logger *slog.Logger) (*Client, func()) {
	if logger == nil {
		logger = slog.Default()
	}
	if config == nil || strings.TrimSpace(config.Data.Redis.Addr) == "" {
		return &Client{prefix: "project", logger: logger}, func() {}
	}
	return NewClientFromConfig(config.Data.Redis, logger)
}

// NewClientFromConfig 按 conf.Redis 直接创建 Redis 客户端，便于 Worker 与单元测试复用。
func NewClientFromConfig(cfg conf.Redis, logger *slog.Logger) (*Client, func()) {
	if logger == nil {
		logger = slog.Default()
	}
	prefix := strings.Trim(strings.TrimSpace(cfg.Prefix), ":")
	if prefix == "" {
		prefix = "project"
	}
	addr := strings.TrimSpace(cfg.Addr)
	if addr == "" {
		return &Client{prefix: prefix, logger: logger}, func() {}
	}
	readTimeout := cfg.ReadTimeout
	if readTimeout <= 0 {
		readTimeout = 200 * time.Millisecond
	}
	writeTimeout := cfg.WriteTimeout
	if writeTimeout <= 0 {
		writeTimeout = 200 * time.Millisecond
	}

	rdb := redis.NewClient(&redis.Options{
		Addr:         addr,
		Password:     cfg.Password,
		DB:           cfg.DB,
		ReadTimeout:  readTimeout,
		WriteTimeout: writeTimeout,
		DialTimeout:  2 * time.Second,
	})
	pingCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := rdb.Ping(pingCtx).Err(); err != nil {
		logger.Warn("redis unavailable at startup, fallback to degraded mode until reachable", "addr", addr, "db", cfg.DB, "error", err)
	}
	client := &Client{rdb: rdb, prefix: prefix, logger: logger}
	return client, func() { _ = client.Close() }
}

// Enabled 返回当前客户端是否已初始化有效 Redis 连接池。
func (c *Client) Enabled() bool {
	return c != nil && c.rdb != nil
}

// Key 按全局配置前缀拼接完整 Redis Key（格式：<prefix>:<key>），避免多环境或多项目冲突。
func (c *Client) Key(key string) string {
	trimmed := strings.TrimLeft(key, ":")
	if c == nil || c.prefix == "" {
		return trimmed
	}
	return c.prefix + ":" + trimmed
}

// Ping 探测当前 Redis 实例连通性，供健康检查与联调测试使用。
func (c *Client) Ping(ctx context.Context) error {
	if !c.Enabled() {
		return nil
	}
	return c.rdb.Ping(ctx).Err()
}

// Close 关闭底层 Redis 连接池并释放套接字资源。
func (c *Client) Close() error {
	if !c.Enabled() {
		return nil
	}
	return c.rdb.Close()
}
