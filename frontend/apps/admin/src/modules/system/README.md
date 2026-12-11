# Admin 系统管理

此目录实现 ADMIN-001 的管理员、管理员组/API 权限，以及系统异常页面。

允许内容：通过注入 Admin Client 完成列表和写操作的页面、root 保护展示和本模块错误状态。

禁止事项：手写 HTTP、绕过权限注册、请求无辅助权限的目录数据、删除或降权 root 对象。

维护方式：每项动作必须同时更新 `navigation` 权限矩阵、加载/空/失败状态和应用内测试；服务端 403 仍是最终授权结果。

## ARCH-REF-001 维护说明

useAdminsPage.ts/useGroupsPage.ts 保存查询、表单、权限判定与请求状态，页面只保留视图和生命周期绑定。行为测试在应用 tests/page-state.spec.ts，root 保护与辅助目录权限不可省略。
