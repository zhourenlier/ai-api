/**
 * 模块说明：Web 客户端 SDK URL 查询参数序列化工具，统一忽略空值字段并拼接查询串。
 */

/** 将可选查询参数字典编码并追加到目标路径末尾。 */
export function appendQuery(
  path: string,
  params?: Record<string, string | number | boolean | undefined | null>,
): string {
  if (!params) return path;
  const search = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) {
    if (value !== undefined && value !== null && value !== '') {
      search.set(key, String(value));
    }
  }
  const encoded = search.toString();
  return encoded ? `${path}?${encoded}` : path;
}
