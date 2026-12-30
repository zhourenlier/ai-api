/**
 * 模块说明：管理后台通用日期时间与整数分金额展示格式化工具。
 */

/** 将 ISO 时间字符串格式化为中文本地日期时间文本。 */
export function formatDateTime(value: string): string {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return new Intl.DateTimeFormat('zh-CN', {
    dateStyle: 'medium',
    timeStyle: 'medium',
  }).format(date);
}

/** 将整数分金额转换为两位小数元字符串（不含币种符号）。 */
export function centsToYuan(cents: number): string {
  return (cents / 100).toFixed(2);
}

/** 将整数分金额按币种格式化为带符号的展示文本（默认人民币 ¥）。 */
export function formatMoneyCents(cents: number, currency = 'CNY'): string {
  const prefix = currency === 'CNY' ? '¥' : `${currency} `;
  return `${prefix}${centsToYuan(cents)}`;
}
