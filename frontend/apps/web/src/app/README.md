# Application Bootstrap

This directory contains Web application startup composition and immutable application configuration.

- Allowed: root Vue composition and construction of Web-private services.
- Forbidden: presentation components, Admin imports, mutable cross-page configuration, and direct HTTP calls.
- Maintenance: keep startup side effects minimal so changing PC/Mobile views never recreates Router, Pinia, or the API client.

## ARCH-REF-001 维护说明

api.ts 是 Public Client 的唯一初始化入口，createWebApi 暴露配置工厂，publicApi 保留当前应用单例。页面仅通过私有客户端访问服务。
