//go:build wireinject

package main

import (
	"github.com/google/wire"
	"project.com/conf"
	data "project.com/data/default"
	"project.com/data/default/operate"
	"project.com/pkg/app"
	"project.com/pkg/auth"
	"project.com/pkg/logging"
	v1 "project.com/services/admin/api/v1"
	"project.com/services/admin/internal/biz"
	"project.com/services/admin/internal/repository"
	appserver "project.com/services/admin/internal/server"
	"project.com/services/common"
)

func wireApp() (*app.HTTPApplication, func(), error) {
	panic(wire.Build(
		provideAdminConfig,
		data.ProviderSet,
		operate.ProviderSet,
		repository.ProviderSet,
		logging.New,
		auth.New,
		common.ProviderSet,
		biz.ProviderSet,
		v1.ProviderSet,
		wire.Bind(new(v1.AuthService), new(*biz.AuthUsecase)),
		wire.Bind(new(v1.AdminService), new(*biz.AdminUsecase)),
		wire.Bind(new(v1.AdminGroupService), new(*biz.AdminGroupUsecase)),
		wire.Bind(new(v1.PermissionService), new(*biz.PermissionUsecase)),
		wire.Bind(new(v1.AuditLogService), new(*biz.AuditLogUsecase)),
		appserver.ProviderSet,
		app.NewHTTPApplication,
	))
}

func provideAdminConfig() *conf.Configs {
	config := conf.NewConfig()
	config.Server.Service = "admin"
	if config.Admin.Http.Port != 0 {
		config.Server.Http = config.Admin.Http
	}
	return config
}
