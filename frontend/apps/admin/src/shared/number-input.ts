/**
 * 模块说明：管理后台筛选输入框的纯数值解析工具，统一正整数 ID 解析逻辑。
 */

/** 将表单或筛选框输入解析为可选正整数，空白或非法值返回 undefined。 */
export function parseOptionalPositiveInt(
  raw: string | number | null | undefined,
): number | undefined {
  if (raw === undefined || raw === null) return undefined;
  const text = String(raw).trim();
  if (!text) return undefined;
  const parsed = Number(text);
  return Number.isInteger(parsed) && parsed > 0 ? parsed : undefined;
}
