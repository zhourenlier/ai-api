# Admin 应用装配

此目录负责创建 Pinia、私有 API Client、路由和根视图。

允许内容：应用启动顺序、依赖注入和仅适用于 Admin 的全局壳层。

禁止事项：业务页面实现、手写 HTTP、Web 资源、持久化业务数据或跨模块权限常量。

维护方式：新增全局服务时先明确其所属模块；只有应用级依赖才能在此装配并通过注入向页面提供。

## ARCH-REF-001 维护说明

bootstrap.ts 负责挂载与会话状态监听；element-plus.ts 安装原有组件和样式；services.ts 负责私有客户端与 Pinia 会话绑定。main.ts 仅调用挂载入口。
