# Worker 启动入口

只处理 Worker 进程装配、信号和生命周期。业务消息处理代码应放在 `internal/worker`，不得写入入口程序。
