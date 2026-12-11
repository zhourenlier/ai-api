# Device Resolution

This directory chooses the Web terminal view while preserving application-level state.

- Allowed: viewport, user-agent, iPadOS compatibility, and resize/orientation listener logic.
- Forbidden: PC/Mobile component imports, feature state, terminal styles, or touch-only classification of wide desktop devices.
- Maintenance: keep the 768px boundary and documented UA policy deterministic, then update the device test matrix with any policy change.

## ARCH-REF-001 维护说明

device.ts 维护原终端算法；useResponsiveView.ts 维护异步加载版本与作用域结束处理；ResponsiveRouteView.vue 仅呈现组件。加载失败仍交给 Vue 错误处理并保留当前视图，不共享终端展示资源。
