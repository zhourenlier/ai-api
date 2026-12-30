/**
 * 模块说明：Admin SDK 查询参数序列化公共辅助函数。
 */

/** 将查询对象序列化为 URL 查询参数，过滤空值与未定义字段。 */
export function appendQuery(path: string, query?: object): string {
  if (!query) return path;
  const search = new URLSearchParams();
  for (const [key, value] of Object.entries(query)) {
    if (
      (typeof value === 'string' || typeof value === 'number' || typeof value === 'boolean') &&
      value !== ''
    ) {
      search.set(key, String(value));
    }
  }
  const serialized = search.toString();
  return serialized ? `${path}?${serialized}` : path;
}
