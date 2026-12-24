# 滑动拼图验证码引擎包 (`server/pkg/captcha`)

## 职责

- 基于开源组件 `github.com/wenlng/go-captcha/v2/slide` 与内置素材库 `go-captcha-assets`，提供线程安全的滑动拼图底图与滑块图生成（Base64 输出）及坐标容差核验能力。
- 屏蔽第三方验证码库细节，向业务层暴露稳定的 `SlideGenerator` 与 `SlideChallenge` 值对象。

## 依赖边界与禁止事项

- 仅允许依赖 Go 标准库、Wire 与 `wenlng/go-captcha*` 库，严禁依赖 `data/*`、Ent、`services/*`、Redis 或 HTTP 框架。
- 拼图坐标持久化、一次性消费与票据签发统一由业务层经 `pkg/redisx.CaptchaStore` 完成。
