# 管理员账号安全加固规格（ADMIN-SECURITY-001）

## 1. 背景与目标

为满足多产品 SaaS 商用后台的合规与防入侵底线，本模块在**精简实用、零重型运维负担**的原则下为管理端提供 4 项核心账号安全能力：

1. **登录失败自动锁定与超管解锁**：连续输错密码达到阈值（默认 5 次）自动锁定账号（默认 15 分钟），超管可在后台一键解锁。
2. **全局后台 IP / CIDR 白名单**：通过配置 `admin_security.ip_whitelist`（留空默认放行）在认证层拦截非白名单来源 IP，返回 `403 ADMIN_IP_FORBIDDEN`。
3. **密码复杂度校验、自助改密与定期提醒**：强制至少 12 位且包含大/小写字母、数字、特殊字符中至少 3 类；管理员可在安全中心自助改密；距上次改密超过 90 天时顶部展示非阻塞提醒条。
4. **谷歌验证器（TOTP 2FA）二次验证**：纯 Go 标准库 RFC 6238 实现（零新增 Go 依赖），密钥经 AES-256-GCM 加密存主库，Redis 90 秒防动态码重放；支持两步登录与前端离线二维码绑定，手机丢失由超管在管理员列表一键重置 2FA（不引入 8 个恢复码表、不引入 `X-Reauth-Token` 弹窗）。

---

## 2. 数据库与缓存设计

### 2.1 主库迁移（`server/migrations/master/20261230000001_add_admin_security.sql`）

仅在主库 `admins` 表新增 3 个可空/带默认值的非破坏性列：

| 列名 | 类型 | 默认值 | 说明 |
| :--- | :--- | :--- | :--- |
| `totp_secret_enc` | `TEXT` | `''` | AES-256-GCM 加密后的 Base32 TOTP 密钥 |
| `totp_enabled` | `BOOLEAN` | `FALSE` | 是否已启用谷歌验证器二次验证 |
| `password_changed_at` | `TIMESTAMPTZ` | `NULL` | 最近一次修改/重置密码的时间（为空时按 `created_at` 计算龄期） |

### 2.2 Redis Key 规范（`server/pkg/redisx/keys/admin_security.go`）

- 登录失败计数：`admin:sec:fail:{username}`（滑动 TTL 默认 900s）
- 账号锁定标记：`admin:sec:lock:{username}`（TTL 默认 900s）
- 两步登录临时挑战：`admin:sec:totp_challenge:{token}`（TTL 默认 300s，消费后单次删除）
- TOTP 绑定临时密钥：`admin:sec:totp_setup:{adminId}`（TTL 默认 600s）
- TOTP 动态码防重放：`admin:sec:totp_used:{adminId}:{code}`（TTL 90s，`SET NX EX` 兼容 Redis 5.x）

---

## 3. 核心接口清单

| 方法与路径 | 鉴权与权限码 | 职责 |
| :--- | :--- | :--- |
| `POST /admin/v1/auth/login` | Public（限流） | 账号密码登录；若已启用 2FA 且未传 `totpCode`，返回 `{ requiresTotp: true, challengeToken }` |
| `POST /admin/v1/auth/login/totp` | Public（限流） | 凭 `challengeToken` + 6 位 `totpCode` 完成两步登录并签发 JWT |
| `GET /admin/v1/auth/security` | PlatformAuth（自助） | 查询当前管理员 2FA 状态、密码龄期/过期提醒、全局 IP 白名单启用状态 |
| `POST /admin/v1/auth/password` | PlatformAuth（自助 + 审计） | 核验旧密码并按复杂度策略修改本人登录密码 |
| `POST /admin/v1/auth/security/totp/setup` | PlatformAuth（自助 + 审计） | 生成临时 Base32 密钥与 `otpauth://` URI 供前端离线生成二维码 |
| `POST /admin/v1/auth/security/totp/enable` | PlatformAuth（自助 + 审计） | 核验 6 位动态码后加密落库正式启用 2FA |
| `POST /admin/v1/auth/security/totp/disable` | PlatformAuth（自助 + 审计） | 核验当前密码与 6 位动态码后关闭 2FA 并清除密钥 |
| `POST /admin/v1/admins/{id}/reset-totp` | PlatformAuth（`system.admin.update` + 审计） | 超级管理员重置目标管理员的 2FA 绑定（受 `isRoot` 保护） |
| `POST /admin/v1/admins/{id}/unlock` | PlatformAuth（`system.admin.update` + 审计） | 超级管理员解除目标管理员的 Redis 登录失败锁定（受 `isRoot` 保护） |

---

## 4. 配置与回滚策略

- 配置文件新增 `admin_security` 段（`ip_whitelist`、`login_lockout`、`password_policy`、`totp`），所有子项均内置安全默认值。
- **回滚**：清空 `admin_security.ip_whitelist` 可立即解除 IP 限制；设置 `password_policy.max_age_days: 0` 可关闭密码过期提醒；若需代码回滚，主库新增的 3 列对旧代码完全向后兼容，严禁物理删列。
