/**
 * 模块说明：Web 客户端 SDK 稳定业务错误码常量，与后端 server/services/api 错误码契约保持严格一致。
 */

/** 客户端业务与认证错误码常量集合。 */
export const WebErrorCode = {
  OK: 'OK',
  UNAUTHORIZED: 'UNAUTHORIZED',
  TOKEN_EXPIRED: 'TOKEN_EXPIRED',
  TOKEN_KICKED: 'TOKEN_KICKED',
  TOKEN_REVOKED: 'TOKEN_REVOKED',
  REFRESH_TOKEN_INVALID: 'REFRESH_TOKEN_INVALID',
  REFRESH_TOKEN_REUSED: 'REFRESH_TOKEN_REUSED',
  REGISTER_DISABLED: 'REGISTER_DISABLED',
  LOGIN_DISABLED: 'LOGIN_DISABLED',
  USERNAME_TAKEN: 'USERNAME_TAKEN',
  PHONE_TAKEN: 'PHONE_TAKEN',
  EMAIL_TAKEN: 'EMAIL_TAKEN',
  USER_CANCELLED: 'USER_CANCELLED',
  USER_DISABLED: 'USER_DISABLED',
  INVALID_OLD_PASSWORD: 'INVALID_OLD_PASSWORD',
  SERVICE_MAINTENANCE: 'SERVICE_MAINTENANCE',
  AUTH_STATE_UNAVAILABLE: 'AUTH_STATE_UNAVAILABLE',
  PRODUCT_KEY_REQUIRED: 'PRODUCT_KEY_REQUIRED',
  DEVICE_CODE_REQUIRED: 'DEVICE_CODE_REQUIRED',
  ENCRYPTION_REQUIRED: 'ENCRYPTION_REQUIRED',
  DECRYPT_FAILED: 'DECRYPT_FAILED',
  RATE_LIMITED: 'RATE_LIMITED',
  QUOTA_EXCEEDED: 'QUOTA_EXCEEDED',
} as const;

export type WebErrorCodeValue = (typeof WebErrorCode)[keyof typeof WebErrorCode];

/** 会话失效的语义分类，便于业务方区分提示语与跳转逻辑。 */
export type SessionInvalidReason = 'kicked' | 'revoked' | 'expired' | 'reused';

/** 触发本地会话自动清理的认证错误码集合。 */
export const SESSION_INVALID_ERROR_CODES = new Set<string>([
  WebErrorCode.TOKEN_KICKED,
  WebErrorCode.TOKEN_REVOKED,
  WebErrorCode.REFRESH_TOKEN_INVALID,
  WebErrorCode.REFRESH_TOKEN_REUSED,
]);

/** 将服务端认证错误码映射为面向客户端应用的会话失效语义原因。 */
export function mapSessionInvalidReason(code: string): SessionInvalidReason {
  switch (code) {
    case WebErrorCode.TOKEN_KICKED:
      return 'kicked';
    case WebErrorCode.REFRESH_TOKEN_REUSED:
      return 'reused';
    case WebErrorCode.TOKEN_EXPIRED:
      return 'expired';
    default:
      return 'revoked';
  }
}
