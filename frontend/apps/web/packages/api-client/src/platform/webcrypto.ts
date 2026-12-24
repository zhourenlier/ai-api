/**
 * 模块说明：基于标准 WebCrypto API（浏览器与 Node 20+ 原生内置）的 RSA-OAEP-256 + AES-256-GCM 密码学适配器。
 */
import { decodeBase64 } from '../core/crypto';
import type { CryptoAdapter } from './types';

/** 将 Uint8Array 视图规范化为独立的标准 ArrayBuffer，避免共享偏移引发 WebCrypto 异常。 */
function toArrayBuffer(bytes: Uint8Array): ArrayBuffer {
  const copy = new Uint8Array(bytes.byteLength);
  copy.set(bytes);
  return copy.buffer;
}

/** 从 SPKI PEM 文本剥离页眉页脚与空白并解码为 DER 字节。 */
function parseSpkiPem(pem: string): ArrayBuffer {
  const body = pem
    .replace(/-----BEGIN PUBLIC KEY-----/g, '')
    .replace(/-----END PUBLIC KEY-----/g, '')
    .replace(/\s+/g, '');
  return toArrayBuffer(decodeBase64(body));
}

/** 创建基于标准 globalThis.crypto.subtle 的平台无关密码学适配器；运行环境不支持时返回 undefined。 */
export function createWebCryptoAdapter(): CryptoAdapter | undefined {
  const webCrypto = globalThis.crypto;
  if (!webCrypto || !webCrypto.subtle || typeof webCrypto.getRandomValues !== 'function') {
    return undefined;
  }
  const subtle = webCrypto.subtle;
  const pubKeyCache = new Map<string, Promise<CryptoKey>>();

  /** 按 PEM 内容缓存导入后的 RSA-OAEP 公钥对象，避免重复解析 SPKI。 */
  function importPublicKey(publicKeyPem: string): Promise<CryptoKey> {
    const cached = pubKeyCache.get(publicKeyPem);
    if (cached) return cached;
    const task = subtle
      .importKey('spki', parseSpkiPem(publicKeyPem), { name: 'RSA-OAEP', hash: 'SHA-256' }, false, [
        'encrypt',
      ])
      .catch((err) => {
        pubKeyCache.delete(publicKeyPem);
        throw err;
      });
    pubKeyCache.set(publicKeyPem, task);
    return task;
  }

  return {
    randomBytes(length: number): Uint8Array {
      const buf = new Uint8Array(length);
      webCrypto.getRandomValues(buf);
      return buf;
    },
    async rsaOaepEncrypt(publicKeyPem: string, plaintext: Uint8Array): Promise<Uint8Array> {
      const key = await importPublicKey(publicKeyPem);
      const encrypted = await subtle.encrypt({ name: 'RSA-OAEP' }, key, toArrayBuffer(plaintext));
      return new Uint8Array(encrypted);
    },
    async aesGcmEncrypt(
      keyBytes: Uint8Array,
      iv: Uint8Array,
      plaintext: Uint8Array,
    ): Promise<Uint8Array> {
      const key = await subtle.importKey(
        'raw',
        toArrayBuffer(keyBytes),
        { name: 'AES-GCM' },
        false,
        ['encrypt'],
      );
      const encrypted = await subtle.encrypt(
        { name: 'AES-GCM', iv: toArrayBuffer(iv) },
        key,
        toArrayBuffer(plaintext),
      );
      return new Uint8Array(encrypted);
    },
    async aesGcmDecrypt(
      keyBytes: Uint8Array,
      iv: Uint8Array,
      ciphertext: Uint8Array,
    ): Promise<Uint8Array> {
      const key = await subtle.importKey(
        'raw',
        toArrayBuffer(keyBytes),
        { name: 'AES-GCM' },
        false,
        ['decrypt'],
      );
      const decrypted = await subtle.decrypt(
        { name: 'AES-GCM', iv: toArrayBuffer(iv) },
        key,
        toArrayBuffer(ciphertext),
      );
      return new Uint8Array(decrypted);
    },
  };
}
