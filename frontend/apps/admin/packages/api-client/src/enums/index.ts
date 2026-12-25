/**
 * 模块说明：Admin SDK 公共业务枚举与中文展示标签，统一与后端 server/model 真相源对齐。
 */

/** 产品用户注册方式标签映射。 */
export const USER_REGISTER_WAY_LABELS: Record<number, string> = {
  0: '未知',
  1: '账号密码',
  2: '后台创建',
  3: '手机号',
  4: '微信',
  5: '邮箱',
  6: 'QQ',
};

/** 用户操作日志类型标签映射。 */
export const USER_OPERATION_TYPE_LABELS: Record<number, string> = {
  1: '修改昵称',
  2: '修改头像',
  3: '修改密码',
  4: '绑定/换绑手机',
  5: '绑定/换绑邮箱',
  6: '用户注销',
  7: '修改个人资料',
  11: '后台创建用户',
  12: '后台修改资料',
  13: '后台重置密码',
  14: '后台启停账号',
  15: '后台注销用户',
  16: '后台强制下线',
};

/** 用户登录会话失效原因标签映射。 */
export const SESSION_REVOKE_REASON_LABELS: Record<number, string> = {
  1: '超设备上限被挤下线',
  2: '同设备重新登录',
  3: '主动退出',
  4: '修改密码下线',
  5: '后台重置密码',
  6: '后台停用账号',
  7: '账号注销',
  8: '后台强制下线',
  9: '刷新凭证异常重放',
};

/** 格式化注册方式中文名称。 */
export function formatRegisterWay(way: number): string {
  return USER_REGISTER_WAY_LABELS[way] ?? `未知(${way})`;
}

/** 格式化用户操作日志类型中文名称。 */
export function formatUserOperationType(type: number): string {
  return USER_OPERATION_TYPE_LABELS[type] ?? `操作(${type})`;
}

/** 套餐类型编码常量（1=会员套餐，2=积分套餐）。 */
export const PLAN_TYPE = {
  MEMBERSHIP: 1,
  POINTS: 2,
} as const;

/** 套餐类型中文标签映射。 */
export const PLAN_TYPE_LABELS: Record<number, string> = {
  1: '会员套餐',
  2: '积分套餐',
};

/** 格式化会话失效原因中文名称。 */
export function formatRevokeReason(reason?: number | null): string {
  if (!reason) return '-';
  return SESSION_REVOKE_REASON_LABELS[reason] ?? `原因(${reason})`;
}
