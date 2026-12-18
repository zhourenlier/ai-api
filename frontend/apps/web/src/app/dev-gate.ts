/**
 * 模块说明：Web 联调沙盒运行环境门禁，仅允许在本地开发（dev）或测试环境（test）访问。
 */

/** 用于判定是否放行 Web 联调沙盒的环境变量子集。 */
export interface WebDevGateEnv {
  DEV?: boolean;
  MODE?: string;
  VITE_APP_ENV?: string;
  VITE_ENABLE_DEV_WEB?: string;
}

const ALLOWED_MODES = new Set(['dev', 'development', 'local', 'test']);

/** 判断当前构建或运行模式是否允许访问 Web 多子产品联调沙盒。 */
export function isDevWebAllowed(env: WebDevGateEnv = import.meta.env): boolean {
  if (env.DEV === true) {
    return true;
  }
  const mode = String(env.MODE ?? '')
    .trim()
    .toLowerCase();
  if (ALLOWED_MODES.has(mode)) {
    return true;
  }
  const appEnv = String(env.VITE_APP_ENV ?? '')
    .trim()
    .toLowerCase();
  if (ALLOWED_MODES.has(appEnv)) {
    return true;
  }
  return (
    String(env.VITE_ENABLE_DEV_WEB ?? '')
      .trim()
      .toLowerCase() === 'true'
  );
}

/** 返回当前运行模式标签，便于在沙盒顶栏或阻断页展示。 */
export function resolveWebRuntimeMode(env: WebDevGateEnv = import.meta.env): string {
  const appEnv = String(env.VITE_APP_ENV ?? '').trim();
  if (appEnv) {
    return appEnv;
  }
  const mode = String(env.MODE ?? '').trim();
  if (mode) {
    return mode;
  }
  return env.DEV ? 'development' : 'production';
}
