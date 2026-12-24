# pkg/storage

本目录提供全系统统一的多云对象存储抽象层与驱动实现，彻底解耦业务层与具体云厂商 SDK，便于从阿里云 OSS 平滑扩展至字节跳动火山引擎 TOS 等多云存储。

## 职责与暴露能力

- `types.go`：定义厂商无关的 `Storage` 核心接口（`PresignPut`、`PutObject`、`DeleteObject`、`PublicURL`、`CDNBaseURL`）、标准化入参/出参结构、错误哨兵及全局统一对象 Key 构造器 `BuildObjectKey`。
- `aliyun_oss.go`：基于阿里云官方 Go SDK v2（`alibabacloud-oss-go-sdk-v2/oss`）实现的阿里云 OSS 驱动。
- `volcengine_tos.go`：字节跳动火山引擎 TOS 驱动扩展槽位，后续接入 `ve-tos-golang-sdk/v2` 时仅需补齐本文件即可零改动切换。
- `noop.go`：本地未启用存储（`storage.enabled: false`）时的安全降级驱动。
- `factory.go`：`NewFromConfig` 工厂函数与 Wire `ProviderSet`，按 `storage.provider` 与 `storage.cdn_provider` 装配存储驱动和解耦后的 CDN 根域名。

## 依赖边界与禁止事项

- 仅允许依赖 Go 标准库、`conf`、`google/uuid`、`google/wire` 与云厂商对象存储 SDK；
- 严禁依赖 `data/*`、`services/*`、Ent、Redis 或业务领域模型；
- 客户端直传预签名 URL 必须指向存储源站公网 Endpoint，公开访问域名由独立的 `cdn` 配置段提供，严禁混用。
