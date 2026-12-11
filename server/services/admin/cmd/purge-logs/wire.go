//go:generate go run -mod=mod github.com/google/wire/cmd/wire
//go:build wireinject

package main

import (
	"github.com/google/wire"
	"project.com/conf"
	data "project.com/data/default"
	"project.com/data/default/operate"
	"project.com/services/admin/internal/biz"
	"project.com/services/admin/internal/repository"
)

func wireRetention() (*biz.RetentionUsecase, func(), error) {
	panic(wire.Build(provideAdminConfig, data.ProviderSet, operate.ProviderSet, repository.ProviderSet, biz.ProviderSet))
}

func provideAdminConfig() *conf.Configs {
	config := conf.NewConfig()
	config.Server.Service = "admin"
	if config.Admin.Http.Port != 0 {
		config.Server.Http = config.Admin.Http
	}
	return config
}
