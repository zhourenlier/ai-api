// Package main 启动管理端 HTTP 服务进程。
package main

import "project.com/pkg/app"

// main 装配并启动管理端 HTTP 服务，收到终止信号后优雅退出。
func main() {
	app.RunWithSignal("admin", wireApp)
}
