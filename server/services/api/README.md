# 用户 API 服务

用户 API 默认监听 `:8000`。HTTP 调用链为 `cmd → internal/server → api/router → api/v1 → internal/biz → internal/repository → data/pkg`；共享 HTTP 能力从 `services/common` 注入。当前没有用户业务接口，biz/repository 仅保留边界 README，禁止 `internal/service`。
