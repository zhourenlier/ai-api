// Package biz 承载用户端核心业务用例，不依赖 Gin、Ent 或底层数据库实现。
package biz

import "github.com/google/wire"

// ProviderSet 聚合用户端业务用例供 Wire 依赖注入使用。
var ProviderSet = wire.NewSet(NewIdentityRateGuard, NewAuthConfigUsecase, NewCaptchaUsecase, NewSmsUsecase, NewEmailUsecase, NewUserUsecase, NewOAuthUsecase, NewEventUsecase, NewStorageUsecase, NewPlanUsecase)
