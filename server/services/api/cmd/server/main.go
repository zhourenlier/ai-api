// Package main 启动用户端业务 API HTTP 服务进程。
package main

import "project.com/pkg/app"

// main 装配并启动用户端 HTTP 服务，收到终止信号后优雅退出。
func main() {
	app.RunWithSignal("api", wireApp)
}
