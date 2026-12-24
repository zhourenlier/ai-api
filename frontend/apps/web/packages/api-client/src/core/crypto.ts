/**
 * 模块说明：Web 客户端 SDK 平台无关传输加密编排（纯 TS Base64/UTF-8 编解码、请求加密信封封装与响应 data 自动解密）。
 */
import type { CryptoAdapter } from '../platform/types';
import type { CryptoResponseData } from '../types';

const BASE64_CHARS = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/';
const AES_KEY_LENGTH = 32;
const GCM_IV_LENGTH = 12;

export const CRYPTO_PROTOCOL_VERSION = 'v1';

export interface EncryptedOutgoingPayload {
  aesKey: Uint8Array;
  headers: Record<string, string>;
  serializedBody?: string;
}

/** 平台无关的字节数组转标准 Base64 编码（不依赖浏览器 btoa 或 Node Buffer）。 */
export function encodeBase64(bytes: Uint8Array): string {
  let out = '';
  for (let i = 0; i < bytes.length; i += 3) {
    const b0 = bytes[i]!;
    const b1 = i + 1 < bytes.length ? bytes[i + 1]! : 0;
    const b2 = i + 2 < bytes.length ? bytes[i + 2]! : 0;
    const triple = (b0 << 16) | (b1 << 8) | b2;
    out += BASE64_CHARS[(triple >> 18) & 0x3f];
    out += BASE64_CHARS[(triple >> 12) & 0x3f];
    out += i + 1 < bytes.length ? BASE64_CHARS[(triple >> 6) & 0x3f] : '=';
    out += i + 2 < bytes.length ? BASE64_CHARS[triple & 0x3f] : '=';
  }
  return out;
}

/** 平台无关的标准 Base64 解码为字节数组（不依赖浏览器 atob 或 Node Buffer）。 */
export function decodeBase64(input: string): Uint8Array {
  const cleaned = input.replace(/[\r\n\s]/g, '');
  if (cleaned.length === 0) return new Uint8Array(0);
  const pad = cleaned.endsWith('==') ? 2 : cleaned.endsWith('=') ? 1 : 0;
  const out = new Uint8Array((cleaned.length * 3) / 4 - pad);
  let pos = 0;
  for (let i = 0; i < cleaned.length; i += 4) {
    const c0 = BASE64_CHARS.indexOf(cleaned[i]!);
    const c1 = BASE64_CHARS.indexOf(cleaned[i + 1]!);
    const c2 = cleaned[i + 2] === '=' ? 0 : BASE64_CHARS.indexOf(cleaned[i + 2]!);
    const c3 = cleaned[i + 3] === '=' ? 0 : BASE64_CHARS.indexOf(cleaned[i + 3]!);
    const triple = (c0 << 18) | (c1 << 12) | (c2 << 6) | c3;
    out[pos++] = (triple >> 16) & 0xff;
    if (cleaned[i + 2] !== '=') out[pos++] = (triple >> 8) & 0xff;
    if (cleaned[i + 3] !== '=') out[pos++] = triple & 0xff;
  }
  return out;
}

/** 将 UTF-8 字符串编码为字节数组。 */
export function encodeUtf8(text: string): Uint8Array {
  return new TextEncoder().encode(text);
}

/** 将 UTF-8 字节数组解码为字符串。 */
export function decodeUtf8(bytes: Uint8Array): string {
  return new TextDecoder().decode(bytes);
}

/** 判断响应信封的 data 字段是否为服务端加密输出结构 { enc: 'v1', iv, ct }。 */
export function isEncryptedResponseData(value: unknown): value is CryptoResponseData {
  if (!value || typeof value !== 'object') return false;
  const candidate = value as Partial<CryptoResponseData>;
  return (
    candidate.enc === CRYPTO_PROTOCOL_VERSION &&
    typeof candidate.iv === 'string' &&
    typeof candidate.ct === 'string'
  );
}

/** 为单次请求生成临时 AES-256 密钥并完成 RSA-OAEP 密钥包裹与可选请求体 AES-GCM 加密。 */
export async function encryptOutgoingPayload(
  crypto: CryptoAdapter,
  publicKeyPem: string,
  body: unknown,
): Promise<EncryptedOutgoingPayload> {
  const aesKey = crypto.randomBytes(AES_KEY_LENGTH);
  const wrappedKeyBytes = await crypto.rsaOaepEncrypt(publicKeyPem, aesKey);
  const wrappedKeyB64 = encodeBase64(wrappedKeyBytes);
  if (body === undefined) {
    return {
      aesKey,
      headers: {
        'X-Encrypt': CRYPTO_PROTOCOL_VERSION,
        'X-Encrypt-Key': wrappedKeyB64,
      },
    };
  }
  const iv = crypto.randomBytes(GCM_IV_LENGTH);
  const plainBytes = encodeUtf8(JSON.stringify(body));
  const cipherBytes = await crypto.aesGcmEncrypt(aesKey, iv, plainBytes);
  return {
    aesKey,
    headers: {
      'X-Encrypt': CRYPTO_PROTOCOL_VERSION,
      'Content-Type': 'application/json',
    },
    serializedBody: JSON.stringify({
      key: wrappedKeyB64,
      iv: encodeBase64(iv),
      data: encodeBase64(cipherBytes),
    }),
  };
}

/** 使用本次请求的临时 AES-256 密钥解密服务端响应的 data 密文并还原原始 JSON 数据。 */
export async function decryptIncomingData(
  crypto: CryptoAdapter,
  aesKey: Uint8Array,
  rawData: unknown,
): Promise<unknown> {
  if (!isEncryptedResponseData(rawData)) {
    return rawData;
  }
  const iv = decodeBase64(rawData.iv);
  const ct = decodeBase64(rawData.ct);
  const plainBytes = await crypto.aesGcmDecrypt(aesKey, iv, ct);
  return JSON.parse(decodeUtf8(plainBytes)) as unknown;
}
