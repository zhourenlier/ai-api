//go:build wireinject

package main

import (
	"github.com/google/wire"
	"project.com/conf"
	"project.com/pkg/app"
	"project.com/pkg/logging"
	appserver "project.com/services/api/internal/server"
	"project.com/services/common"
)

func wireApp() (*app.HTTPApplication, func(), error) {
	panic(wire.Build(conf.ProviderConfSet, logging.New, common.ProviderSet, appserver.ProviderSet, app.NewHTTPApplication))
}
