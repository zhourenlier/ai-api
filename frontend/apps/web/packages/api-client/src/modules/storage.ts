/**
 * 模块说明：Web 客户端 SDK 对象存储模块，封装客户端直传预签名申请接口（不直接暴露云存储密钥）。
 */
import type { InternalRequestOptions } from '../core/transport';
import type { RequestOptions, StorageUploadSignData, StorageUploadSignInput } from '../types';

export interface StorageModule {
  createUploadSign(
    input: StorageUploadSignInput,
    options?: RequestOptions,
  ): Promise<StorageUploadSignData>;
}

/** 创建对象存储直传签名模块：前端获取限时 PUT 预签名地址后直传云存储，再将 objectKey 写入业务接口。 */
export function createStorageModule(
  request: <T>(path: string, opts?: InternalRequestOptions) => Promise<T>,
): StorageModule {
  return Object.freeze<StorageModule>({
    createUploadSign: (input, options = {}) =>
      request<StorageUploadSignData>('/api/v1/storage/upload-sign', {
        ...options,
        method: 'POST',
        body: input,
        productScoped: true,
      }),
  });
}
