// Package main 启动跨产品公共支付页与第三方 Webhook 网关 HTTP 服务进程。
package main

import "project.com/pkg/app"

// main 装配并启动公共网关 HTTP 服务，收到终止信号后优雅退出。
func main() {
	app.RunWithSignal("common", wireApp)
}
