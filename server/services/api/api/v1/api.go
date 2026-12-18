// Package v1 负责用户端 HTTP 请求绑定、上下文读取与公开响应 DTO 转换。
package v1

import (
	"context"

	"github.com/google/wire"
	"project.com/services/api/model"
)

// UserService 定义用户端用户注册、登录与公开信息查询的窄业务接口。
type UserService interface {
	Register(ctx context.Context, target model.ProductTarget, input model.UserRegisterInput, requestID string) (model.User, error)
	Login(ctx context.Context, target model.ProductTarget, input model.UserLoginInput) (model.UserLoginResult, error)
	Get(ctx context.Context, target model.ProductTarget, userID int) (model.User, error)
}

// EventService 定义用户端推广渠道事件上报的窄业务接口。
type EventService interface {
	Report(ctx context.Context, target model.ProductTarget, input model.SourceEventReportInput, requestID string) (model.SourceEventReportResult, error)
}

// Servers 聚合用户端全部模块的 HTTP Handler 供路由注册使用。
type Servers struct {
	User  *UserServer
	Event *EventServer
}

// NewServers 聚合用户端 HTTP Handler 实例。
func NewServers(user *UserServer, event *EventServer) *Servers {
	return &Servers{User: user, Event: event}
}

// ProviderSet 聚合用户端 HTTP Handler 构造器供 Wire 注入使用。
var ProviderSet = wire.NewSet(NewUserServer, NewEventServer, NewServers)
