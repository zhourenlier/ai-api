/**
 * 模块说明：管理后台「加解密调试」页面状态与操作封装，通过私有 Admin SDK 调用加密与解密调试接口。
 */
import { ref } from 'vue';
import {
  isApiError,
  type AdminCryptoEncryptResult,
  type CryptoRequestEnvelope,
  type CryptoResponseData,
} from '@project/api-client';
import { useAdminApi } from '../../app/services';

/** 将接口或运行时错误格式化为可读中文提示。 */
function formatError(error: unknown, fallback: string): string {
  if (isApiError(error) || error instanceof Error) {
    return error.message || fallback;
  }
  return fallback;
}

/** 美化合法 JSON 字符串以便阅读，非合法 JSON 时原样返回。 */
function prettyJson(raw: string): string {
  try {
    return JSON.stringify(JSON.parse(raw), null, 2);
  } catch {
    return raw;
  }
}

/** 从响应输入中解析出 CryptoResponseData（支持直接粘贴 data 对象或整段响应信封）。 */
function parseResponseCipher(raw: string): CryptoResponseData {
  const parsed = JSON.parse(raw) as Record<string, unknown>;
  const target =
    parsed &&
    typeof parsed === 'object' &&
    'data' in parsed &&
    parsed.data &&
    typeof parsed.data === 'object'
      ? (parsed.data as Record<string, unknown>)
      : parsed;
  if (
    typeof target.enc !== 'string' ||
    typeof target.iv !== 'string' ||
    typeof target.ct !== 'string'
  ) {
    throw new Error('响应密文必须包含 enc、iv、ct 字段');
  }
  return { enc: target.enc, iv: target.iv, ct: target.ct };
}

/** 创建管理端「加解密调试」页面的响应式状态与加解密操作方法。 */
export function useCryptoDebugPage() {
  const apiClient = useAdminApi();

  const encryptInput = ref('{\n  "username": "alice",\n  "password": "Password123!"\n}');
  const encryptLoading = ref(false);
  const encryptError = ref('');
  const encryptResult = ref<AdminCryptoEncryptResult | null>(null);
  const encryptEnvelopeJson = ref('');

  const decryptTarget = ref<'request' | 'response'>('request');
  const decryptPayloadInput = ref('');
  const decryptKeyInput = ref('');
  const decryptAesKeyInput = ref('');
  const decryptLoading = ref(false);
  const decryptError = ref('');
  const decryptPlaintext = ref('');
  const decryptAesKeyOutput = ref('');

  /** 调用后端调试加密接口，生成请求密文信封与临时 AES 密钥。 */
  async function handleEncrypt(): Promise<void> {
    encryptError.value = '';
    encryptLoading.value = true;
    try {
      const res = await apiClient.encryptCryptoPayload({ plaintext: encryptInput.value });
      encryptResult.value = res;
      encryptEnvelopeJson.value = JSON.stringify(res.envelope, null, 2);
    } catch (error) {
      encryptError.value = formatError(error, '加密失败');
    } finally {
      encryptLoading.value = false;
    }
  }

  /** 将左侧刚生成的请求密文信封一键填入右侧解密面板以便快速联调验证。 */
  function fillDecryptFromEncrypt(): void {
    if (!encryptResult.value) return;
    decryptTarget.value = 'request';
    decryptPayloadInput.value = JSON.stringify(encryptResult.value.envelope, null, 2);
    decryptKeyInput.value = encryptResult.value.envelope.key;
    decryptAesKeyInput.value = encryptResult.value.aesKeyBase64;
    decryptError.value = '';
  }

  /** 调用后端调试解密接口，还原抓包请求信封或响应 data 明文。 */
  async function handleDecrypt(): Promise<void> {
    decryptError.value = '';
    decryptPlaintext.value = '';
    decryptAesKeyOutput.value = '';
    decryptLoading.value = true;
    try {
      if (decryptTarget.value === 'request') {
        const envelope = JSON.parse(decryptPayloadInput.value) as CryptoRequestEnvelope;
        const res = await apiClient.decryptCryptoPayload({ target: 'request', envelope });
        decryptPlaintext.value = prettyJson(res.plaintext);
        decryptAesKeyOutput.value = res.aesKeyBase64;
      } else {
        const encryptedData = parseResponseCipher(decryptPayloadInput.value);
        const res = await apiClient.decryptCryptoPayload({
          target: 'response',
          encryptedData,
          key: decryptKeyInput.value.trim() || undefined,
          aesKeyBase64: decryptAesKeyInput.value.trim() || undefined,
        });
        decryptPlaintext.value = prettyJson(res.plaintext);
        decryptAesKeyOutput.value = res.aesKeyBase64;
      }
    } catch (error) {
      decryptError.value =
        error instanceof SyntaxError
          ? '输入内容不是合法 JSON 格式，请检查后重试'
          : formatError(error, '解密失败');
    } finally {
      decryptLoading.value = false;
    }
  }

  return {
    encryptInput,
    encryptLoading,
    encryptError,
    encryptResult,
    encryptEnvelopeJson,
    decryptTarget,
    decryptPayloadInput,
    decryptKeyInput,
    decryptAesKeyInput,
    decryptLoading,
    decryptError,
    decryptPlaintext,
    decryptAesKeyOutput,
    handleEncrypt,
    fillDecryptFromEncrypt,
    handleDecrypt,
  };
}
