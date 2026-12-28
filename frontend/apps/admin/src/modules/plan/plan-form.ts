/**
 * 模块说明：管理后台套餐表单公共状态模型、元/分无损换算、时长展示格式化与 params JSON 解析辅助。
 */
import type { AdminPlanPaymentConfig, PlanDurationUnit, PlanStatus } from '@project/api-client';
import { PLAN_STATUS } from '../../shared/status';

/** 套餐公共基础表单状态（金额按“元”编辑，提交时无损换算为整数分）。 */
export interface PlanBaseFormState {
  code: string;
  name: string;
  subtitle: string;
  badge: string;
  currency: string;
  priceYuan: number;
  originalPriceYuan: number;
  allowCustomPrice: boolean;
  status: PlanStatus;
  sortOrder: number;
  remark: string;
  wechatMchId: string;
  alipayMchId: string;
  iosProductId: string;
  androidProductId: string;
  autoRenew: boolean;
  paramsJson: string;
}

/** 会员版本数字枚举下拉选项（1:标准, 2:高级, 3:超级, 4:旗舰）。 */
export const MEMBERSHIP_VERSION_OPTIONS: ReadonlyArray<{
  label: string;
  value: 1 | 2 | 3 | 4;
}> = [
  { label: '标准（1）', value: 1 },
  { label: '高级（2）', value: 2 },
  { label: '超级（3）', value: 3 },
  { label: '旗舰（4）', value: 4 },
];

/** 将会员版本数字（1~4）格式化为中文展示名称。 */
export function formatMembershipVersion(version?: number): string {
  switch (version) {
    case 1:
      return '标准版';
    case 2:
      return '高级版';
    case 3:
      return '超级版';
    case 4:
      return '旗舰版';
    default:
      return '标准版';
  }
}

/** 会员套餐授权时长单位下拉选项。 */
export const PLAN_DURATION_UNIT_OPTIONS: ReadonlyArray<{
  label: string;
  value: PlanDurationUnit;
}> = [
  { label: '天', value: 'day' },
  { label: '月', value: 'month' },
  { label: '年', value: 'year' },
  { label: '永久有效', value: 'lifetime' },
];

/** 构造新建套餐时的公共字段默认表单状态。 */
export function createDefaultPlanBaseForm(): PlanBaseFormState {
  return {
    code: '',
    name: '',
    subtitle: '',
    badge: '',
    currency: 'CNY',
    priceYuan: 0,
    originalPriceYuan: 0,
    allowCustomPrice: false,
    status: PLAN_STATUS.ENABLED,
    sortOrder: 100,
    remark: '',
    wechatMchId: '',
    alipayMchId: '',
    iosProductId: '',
    androidProductId: '',
    autoRenew: false,
    paramsJson: '{}',
  };
}

/** 将整数分无损转换为两位小数的“元”数值供表单编辑。 */
export function centsToYuan(cents: number): number {
  return Number((cents / 100).toFixed(2));
}

/** 将表单“元”数值四舍五入为非负整数分。 */
export function yuanToCents(yuan: number): number {
  if (!Number.isFinite(yuan) || yuan < 0) return 0;
  return Math.round(yuan * 100);
}

/** 将整数分格式化为带币种符号的金额展示文本。 */
export function formatPriceCents(cents: number, currency = 'CNY'): string {
  const symbol = currency === 'CNY' ? '¥' : `${currency} `;
  return `${symbol}${(cents / 100).toFixed(2)}`;
}

/** 格式化会员套餐授权时长为易读中文文案。 */
export function formatMembershipDuration(unit: PlanDurationUnit, value: number): string {
  switch (unit) {
    case 'lifetime':
      return '永久有效';
    case 'day':
      return `${value} 天`;
    case 'month':
      return `${value} 个月`;
    case 'year':
      return `${value} 年`;
    default:
      return `${value} ${unit}`;
  }
}

/** 从公共表单提取提交给后端的支付扩展配置对象。 */
export function buildPaymentConfigPayload(form: PlanBaseFormState): AdminPlanPaymentConfig {
  return {
    wechatMchId: form.wechatMchId.trim(),
    alipayMchId: form.alipayMchId.trim(),
    iosProductId: form.iosProductId.trim(),
    androidProductId: form.androidProductId.trim(),
    autoRenew: form.autoRenew,
  };
}

/** 将后端返回的 params 对象格式化为缩进 JSON 文本。 */
export function stringifyParamsJson(params?: Record<string, unknown>): string {
  if (!params || Object.keys(params).length === 0) return '{}';
  return JSON.stringify(params, null, 2);
}

/** 解析并校验扩展参数 params JSON 文本，强制要求为合法 JSON 对象。 */
export function parseParamsJson(raw: string): {
  ok: boolean;
  value?: Record<string, unknown>;
  message?: string;
} {
  const trimmed = raw.trim();
  if (!trimmed) {
    return { ok: true, value: {} };
  }
  try {
    const parsed: unknown = JSON.parse(trimmed);
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      return { ok: false, message: '扩展参数 params 必须为 JSON 对象（例如 {"highlight": true}）' };
    }
    return { ok: true, value: parsed as Record<string, unknown> };
  } catch {
    return { ok: false, message: '扩展参数 params 不是合法的 JSON 格式' };
  }
}
