# 内部子系统接入指南（`sysKey` 内部令牌）

本文档说明可信内部子系统如何通过 `Authorization: sysKey <JWT>` 免用户登录调用用户端 `api` 服务（`/api/v1/*`）。

> **安全红线**：`sysKey` 签名密钥**仅限服务端私有配置持有**，严禁下发至浏览器、小程序或移动端客户端，严禁提交至 Git 仓库。

---

## 1. 请求头规范

```http
GET /api/v1/users/me
X-Product-Key: test
Authorization: sysKey <header>.<payload>.<signature>
```

- 必须携带 `X-Product-Key`，且与令牌内 `pk` 完全一致。
- 无需携带 `X-Device-Code`（服务端默认回填 `internal:<client_id>`，也可在 `dc` 字段中自定义）。
- 默认豁免传输层加密（若子系统配置了 `encrypt_required: true`，则需按全局 `crypto.mode` 加密传输）。

## 2. JWT 结构（HS256，只签名不加密）

- **Header**：`{ "alg": "HS256", "typ": "JWT", "kid": "<client_id>" }`
- **Payload**：
  ```json
  {
    "iss": "internal",
    "uid": 10086,
    "pk": "test",
    "dc": "internal-crm",
    "iat": 1766457600,
    "exp": 1766457900
  }
  ```
- **约束**：
  - `exp - iat` 不得超过服务端配置的 `internal_auth.max_ttl`（默认 `300s`）。
  - 有效期内同一令牌可复用或用于网络超时安全重试（防重复写操作由具体业务接口的幂等键控制）。
  - 内部调用不占用目标用户的 3 台在线设备上限，但仍要求目标用户存在且 `status = 1`（启用中）。

## 3. 禁止路由黑名单（`403 INTERNAL_ROUTE_FORBIDDEN`）

以下强绑定密码校验或当前设备会话的接口由代码内置禁止 `sysKey` 调用（同时支持在 `config.yaml` 的 `internal_auth.denied_routes` 中追加）：

- `POST /api/v1/users`
- `POST /api/v1/users/login`
- `POST /api/v1/users/token/refresh`
- `POST /api/v1/users/logout`
- `POST /api/v1/users/me/password`
- `POST /api/v1/users/me/cancel`

## 4. 错误码

| HTTP | `code` | 含义 |
| :--- | :--- | :--- |
| 401 | `INTERNAL_TOKEN_INVALID` | 内部鉴权未启用、格式错误、`kid` 未注册或签名错误 |
| 401 | `INTERNAL_TOKEN_EXPIRED` | 令牌过期、`exp - iat` 超出上限或 `iat` 超前 |
| 401 | `INTERNAL_USER_INVALID` | 目标 `uid` 不存在、已停用或已注销 |
| 403 | `INTERNAL_CLIENT_DISABLED` | 子系统已被停用（`status != 1`） |
| 403 | `INTERNAL_IP_FORBIDDEN` | 来源 IP 未命中该子系统 `ip_whitelist` |
| 403 | `INTERNAL_PRODUCT_FORBIDDEN` | `pk` 与 `X-Product-Key` 不一致或未在 `allowed_products` 授权范围内 |
| 403 | `INTERNAL_ROUTE_FORBIDDEN` | 命中禁止路由黑名单 |
| 503 | `AUTH_STATE_UNAVAILABLE` | 产品子库暂不可用 |

## 5. 各语言签发示例

### Go（直接调用 `pkg/internalauth`）

```go
tok, err := internalauth.Sign(internalauth.SignInput{
    ClientID:   "crm_system",
    Secret:     os.Getenv("CRM_SYSKEY_SECRET"),
    UserID:     10086,
    ProductKey: "test",
    TTL:        5 * time.Minute,
})
// Header: Authorization: "sysKey " + tok
```

### Node.js（零依赖标准 `node:crypto`）

```ts
import { createHmac } from 'node:crypto';

function signSysKey(clientId: string, secret: string, uid: number, pk: string, ttlSec = 300) {
  const now = Math.floor(Date.now() / 1000);
  const b64 = (obj: object) => Buffer.from(JSON.stringify(obj)).toString('base64url');
  const header = b64({ alg: 'HS256', typ: 'JWT', kid: clientId });
  const payload = b64({ iss: 'internal', uid, pk, iat: now, exp: now + ttlSec });
  const sig = createHmac('sha256', secret).update(`${header}.${payload}`).digest('base64url');
  return `sysKey ${header}.${payload}.${sig}`;
}
```

### PHP（零依赖标准 `hash_hmac`）

```php
function signSysKey(string $clientId, string $secret, int $uid, string $pk, int $ttlSec = 300): string {
    $now = time();
    $b64 = fn(array $data) => rtrim(strtr(base64_encode(json_encode($data)), '+/', '-_'), '=');
    $header = $b64(['alg' => 'HS256', 'typ' => 'JWT', 'kid' => $clientId]);
    $payload = $b64(['iss' => 'internal', 'uid' => $uid, 'pk' => $pk, 'iat' => $now, 'exp' => $now + $ttlSec]);
    $sig = rtrim(strtr(base64_encode(hash_hmac('sha256', "$header.$payload", $secret, true)), '+/', '-_'), '=');
    return "sysKey $header.$payload.$sig";
}
```

## 6. 本地联调命令

```bash
go -C server run ./cmd/syskey -config deploy/configs/config.yaml -client crm_system -uid 1 -pk test
```
