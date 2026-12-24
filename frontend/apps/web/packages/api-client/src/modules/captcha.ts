/**
 * 模块说明：Web 客户端 SDK 滑动拼图验证码业务模块（拼图生成与一次性票据核验）。
 */
import type { InternalRequestOptions } from '../core/transport';
import type {
  RequestOptions,
  SlideCaptchaChallengeData,
  SlideCaptchaVerifyData,
  SlideCaptchaVerifyInput,
} from '../types';

export interface CaptchaModule {
  createSlide(options?: RequestOptions): Promise<SlideCaptchaChallengeData>;
  verifySlide(
    input: SlideCaptchaVerifyInput,
    options?: RequestOptions,
  ): Promise<SlideCaptchaVerifyData>;
}

/** 创建滑动拼图验证码模块，所有请求自动携带当前产品标识与设备码。 */
export function createCaptchaModule(
  request: <T>(path: string, opts?: InternalRequestOptions) => Promise<T>,
): CaptchaModule {
  return Object.freeze<CaptchaModule>({
    createSlide: (options = {}) =>
      request<SlideCaptchaChallengeData>('/api/v1/captcha/slide', {
        ...options,
        method: 'POST',
        productScoped: true,
        skipAutoRefresh: true,
      }),
    verifySlide: (input, options = {}) =>
      request<SlideCaptchaVerifyData>('/api/v1/captcha/slide/verify', {
        ...options,
        method: 'POST',
        body: input,
        productScoped: true,
        skipAutoRefresh: true,
      }),
  });
}
