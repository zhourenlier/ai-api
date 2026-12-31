# 短信记录与产品短信配置模块 (`src/modules/sms`)

## 职责

- 提供管理后台「短信记录」页面（`SmsLogsPage.vue` + `useSmsLogsPage.ts`），支持按手机号（精确筛选，展示恒脱敏）、场景、发送状态（成功/重试中/失败）、通道、消息 ID 与时间区间分页排查当前产品的短信发送记录。
- 提供「签名与模板设置」弹窗，只读展示全局默认短信通道/签名/模板，支持为当前产品配置签名与场景模板覆盖（空串清除覆盖自动回退全局），并实时预览合并后的生效配置。

## 关键约束

- 挂载 `ProductContextBanner` 并监听 `productStore.currentProductKey` 变化自动重载列表与关闭弹窗。
- 所有请求经私有 `@project/api-client` 发起，严禁手写 `fetch`/`axios` 或在界面展示明文验证码/云厂商 AK/SK。
