/**
 * 模块说明：Admin SDK 加解密调试模块（受 system.crypto.debug 权限与操作审计保护）。
 */
import type { AdminClient, AdminCryptoDecryptResult, AdminCryptoEncryptResult } from '../types';
import type { AdminRequestFn } from './system';

export type AdminCryptoMethods = Pick<AdminClient, 'encryptCryptoPayload' | 'decryptCryptoPayload'>;

/** 创建管理端传输加密调试接口模块。 */
export function createAdminCryptoModule(request: AdminRequestFn): AdminCryptoMethods {
  return {
    encryptCryptoPayload: (input, options) =>
      request<AdminCryptoEncryptResult>('/admin/v1/crypto/encrypt', {
        ...options,
        authenticated: true,
        body: input,
        method: 'POST',
      }),
    decryptCryptoPayload: (input, options) =>
      request<AdminCryptoDecryptResult>('/admin/v1/crypto/decrypt', {
        ...options,
        authenticated: true,
        body: input,
        method: 'POST',
      }),
  };
}
