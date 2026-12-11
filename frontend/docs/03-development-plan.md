# 前端开发计划

新增业务按“需求 → OpenAPI → 应用私有 API Client → 共享领域状态 → PC/Mobile 页面 → 应用内测试 → 流程日志和性能记录”的顺序实施。任一接口改动必须先更新唯一 OpenAPI 契约。

## 目标结构

```text
frontend/apps/
├─ admin/
│  ├─ package.json + package-lock.json
│  ├─ packages/api-client/
│  ├─ src/{app,layouts,navigation,router,modules,shared,assets,styles}/
│  └─ tests/
└─ web/
   ├─ package.json + package-lock.json
   ├─ packages/api-client/
   ├─ src/{app,router,modules,layouts,shared,assets,styles}/
   └─ tests/
```

Admin 与 Web 各自维护 Vite、TypeScript、ESLint、Vitest 和环境类型配置。前端根目录不再是 npm workspace，不保留共享包、共享工具配置或集中测试；仓库级任务只负责依次调用两个应用，不被应用运行时导入。

## 实施阶段

1. 文档门禁：确认 FE-ARCH-001 的范围、权限矩阵、终端算法、失败路径、测试和回滚。
2. 隔离骨架：为两个应用建立独立依赖、锁文件、工具链、私有客户端和测试目录，移除根共享运行时资源。
3. 客户端迁移：分别生成 OpenAPI 类型，建立实例化传输层和类型化错误，迁移页面调用并增加契约漂移校验。
4. Admin：Element Plus 按需导入；实现 PC 壳层、登录与会话状态机、权限注册、Dashboard、403/404 和 ADMIN-001 页面。
5. Web：移除 Element Plus；实现 PC/Mobile 两套布局、终端识别、成对路由注册、首页两端视图及本应用共享健康状态。
6. 测试审核：两个应用独立执行检查和生产构建，再执行隔离门禁、浏览器矩阵与完整 `task validate`。

## 维护规则

- Admin 模块只能引用 Admin 内部资源；Web 模块只能引用 Web 内部资源。
- Web 每个路由必须在同一变更中提供 PC/Mobile 视图、两端样式/素材和测试；只实现一端视为未完成。
- PC/Mobile 可共享无展示依赖的领域逻辑，禁止通过 `shared` 间接共享展示组件、布局、样式或素材。
- 新增非空目录必须包含 `README.md`，说明职责、允许内容、禁止事项和维护方式。
- 先分别通过应用级门禁，再进行跨应用集成审核；任何共享依赖兜底或契约漂移均阻断交付。


## ARCH-REF-001 渐进式结构优化

Admin navigation/admin-route-manifest.ts 是业务路由与菜单元数据唯一来源；router 按 routes/guards/access/redirect 组织。app/bootstrap.ts 负责挂载，element-plus.ts 安装原有按需组件，services.ts 保持客户端与会话绑定。system/useAdminsPage、useGroupsPage 与 audit/useAuditLogList 管理状态；Vue 保留展示和生命周期绑定。两套 api-client 各自按 types/errors/transport/client/index 组织，禁止跨应用复用。Web app/api.ts 是初始化入口，device 与 useResponsiveView 分别负责设备判断和视图加载。
