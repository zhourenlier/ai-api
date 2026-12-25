/**
 * 模块说明：管理后台公共实体状态常量、中文展示标签与 Element Plus Tag 样式映射。
 * 数值编码与后端 `server/model/*.go` 及 OpenAPI 契约保持完全一致。
 */
import type {
  AdminStatus,
  MaintenanceStatus,
  PlanStatus,
  ProductStatus,
  ProductUserStatus,
} from '@project/api-client';

/** Element Plus Tag 支持的类型别名。 */
export type StatusTagType = 'success' | 'info' | 'warning' | 'danger' | 'primary';

/** 管理员状态编码常量（0=停用，1=启用，2=已删除）。 */
export const ADMIN_STATUS = {
  DISABLED: 0,
  ENABLED: 1,
  DELETED: 2,
} as const;

/** 管理员状态筛选/表单选项（仅含可写入的启用与停用）。 */
export const ADMIN_STATUS_OPTIONS: ReadonlyArray<{ label: string; value: AdminStatus }> = [
  { label: '启用', value: ADMIN_STATUS.ENABLED },
  { label: '停用', value: ADMIN_STATUS.DISABLED },
];

/** 格式化管理员状态中文名称。 */
export function formatAdminStatus(status: number): string {
  switch (status) {
    case ADMIN_STATUS.ENABLED:
      return '启用';
    case ADMIN_STATUS.DISABLED:
      return '停用';
    case ADMIN_STATUS.DELETED:
      return '已删除';
    default:
      return `未知(${status})`;
  }
}

/** 返回管理员状态对应的 Element Plus Tag 样式类型。 */
export function adminStatusTagType(status: number): StatusTagType {
  switch (status) {
    case ADMIN_STATUS.ENABLED:
      return 'success';
    case ADMIN_STATUS.DISABLED:
      return 'info';
    case ADMIN_STATUS.DELETED:
      return 'danger';
    default:
      return 'info';
  }
}

/** 产品生命周期状态编码常量（0=停用，1=待建库，2=建库中，3=已就绪，4=建库失败）。 */
export const PRODUCT_STATUS = {
  DISABLED: 0,
  PENDING: 1,
  PROVISIONING: 2,
  READY: 3,
  FAILED: 4,
} as const;

/** 产品状态下拉选项。 */
export const PRODUCT_STATUS_OPTIONS: ReadonlyArray<{ label: string; value: ProductStatus }> = [
  { label: '已就绪', value: PRODUCT_STATUS.READY },
  { label: '待建库', value: PRODUCT_STATUS.PENDING },
  { label: '建库中', value: PRODUCT_STATUS.PROVISIONING },
  { label: '建库失败', value: PRODUCT_STATUS.FAILED },
  { label: '已停用', value: PRODUCT_STATUS.DISABLED },
];

/** 格式化产品状态中文名称。 */
export function formatProductStatus(status: number): string {
  switch (status) {
    case PRODUCT_STATUS.READY:
      return '已就绪';
    case PRODUCT_STATUS.PENDING:
      return '待建库';
    case PRODUCT_STATUS.PROVISIONING:
      return '建库中';
    case PRODUCT_STATUS.FAILED:
      return '建库失败';
    case PRODUCT_STATUS.DISABLED:
      return '已停用';
    default:
      return `未知(${status})`;
  }
}

/** 返回产品状态对应的 Element Plus Tag 样式类型。 */
export function productStatusTagType(status: number): StatusTagType {
  switch (status) {
    case PRODUCT_STATUS.READY:
      return 'success';
    case PRODUCT_STATUS.PENDING:
      return 'warning';
    case PRODUCT_STATUS.PROVISIONING:
      return 'primary';
    case PRODUCT_STATUS.FAILED:
      return 'danger';
    case PRODUCT_STATUS.DISABLED:
      return 'info';
    default:
      return 'info';
  }
}

/** 单产品维护通知开关状态编码常量（0=已关闭，1=维护中）。 */
export const MAINTENANCE_STATUS = {
  DISABLED: 0,
  ENABLED: 1,
} as const;

/** 维护通知状态选项。 */
export const MAINTENANCE_STATUS_OPTIONS: ReadonlyArray<{
  label: string;
  value: MaintenanceStatus;
}> = [
  { label: '已关闭', value: MAINTENANCE_STATUS.DISABLED },
  { label: '维护开启中', value: MAINTENANCE_STATUS.ENABLED },
];

/** 格式化维护通知状态中文名称。 */
export function formatMaintenanceStatus(status: number): string {
  return status === MAINTENANCE_STATUS.ENABLED ? '维护开启中' : '已关闭';
}

/** 返回维护通知状态对应的 Element Plus Tag 样式类型。 */
export function maintenanceStatusTagType(status: number): StatusTagType {
  return status === MAINTENANCE_STATUS.ENABLED ? 'warning' : 'info';
}

/** 产品子库用户状态编码常量（0=已停用，1=正常，2=已注销）。 */
export const PRODUCT_USER_STATUS = {
  DISABLED: 0,
  ENABLED: 1,
  CANCELLED: 2,
} as const;

/** 产品用户状态筛选选项（含已注销）。 */
export const PRODUCT_USER_STATUS_OPTIONS: ReadonlyArray<{
  label: string;
  value: ProductUserStatus;
}> = [
  { label: '正常', value: PRODUCT_USER_STATUS.ENABLED },
  { label: '已停用', value: PRODUCT_USER_STATUS.DISABLED },
  { label: '已注销', value: PRODUCT_USER_STATUS.CANCELLED },
];

/** 格式化产品用户状态中文名称。 */
export function formatProductUserStatus(status: number): string {
  switch (status) {
    case PRODUCT_USER_STATUS.ENABLED:
      return '正常';
    case PRODUCT_USER_STATUS.DISABLED:
      return '已停用';
    case PRODUCT_USER_STATUS.CANCELLED:
      return '已注销';
    default:
      return `未知(${status})`;
  }
}

/** 返回产品用户状态对应的 Element Plus Tag 样式类型。 */
export function productUserStatusTagType(status: number): StatusTagType {
  switch (status) {
    case PRODUCT_USER_STATUS.ENABLED:
      return 'success';
    case PRODUCT_USER_STATUS.DISABLED:
      return 'info';
    case PRODUCT_USER_STATUS.CANCELLED:
      return 'danger';
    default:
      return 'info';
  }
}

/** 套餐上下架状态编码常量（0=禁用，1=启用）。 */
export const PLAN_STATUS = {
  DISABLED: 0,
  ENABLED: 1,
} as const;

/** 套餐状态筛选与表单选项。 */
export const PLAN_STATUS_OPTIONS: ReadonlyArray<{
  label: string;
  value: PlanStatus;
}> = [
  { label: '启用', value: PLAN_STATUS.ENABLED },
  { label: '禁用', value: PLAN_STATUS.DISABLED },
];

/** 格式化套餐状态中文名称。 */
export function formatPlanStatus(status: number): string {
  return status === PLAN_STATUS.ENABLED ? '启用' : '禁用';
}

/** 返回套餐状态对应的 Element Plus Tag 样式类型。 */
export function planStatusTagType(status: number): StatusTagType {
  return status === PLAN_STATUS.ENABLED ? 'success' : 'info';
}
