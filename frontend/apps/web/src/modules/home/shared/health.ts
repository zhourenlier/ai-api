/**
 * 模块说明：PC 与 Mobile 首页共享的健康检查 Pinia Store，经可移植 Web SDK 拉取服务状态。
 */
import { computed, ref } from 'vue';
import { defineStore } from 'pinia';
import {
  ApiError,
  type HealthData,
  type RequestOptions,
  type SystemModule,
} from '@project/api-client';
import { lastResponseRequestId, webSdk } from '../../../app/api';

export type HealthStatus = 'idle' | 'loading' | 'success' | 'error';

export type HealthClient = Pick<SystemModule, 'health'>;

export interface HealthRefreshOptions extends RequestOptions {
  force?: boolean;
}

/** 创建跨终端共享的健康检查 Store。 */
export function createHealthStore(
  client: HealthClient,
  getRequestId = () => lastResponseRequestId.value,
) {
  return defineStore('web-health', () => {
    const status = ref<HealthStatus>('idle');
    const data = ref<HealthData | null>(null);
    const requestIdValue = ref<string | null>(null);
    const error = ref<ApiError | null>(null);
    let inFlight: Promise<void> | undefined;

    const isLoading = computed(() => status.value === 'loading');
    const isReady = computed(() => status.value === 'success');
    const service = computed(() => data.value?.service ?? null);
    const requestId = computed(() => requestIdValue.value ?? error.value?.requestId ?? null);

    /** 首次加载健康状态（已加载时直接复用）。 */
    function ensureLoaded(): Promise<void> {
      return status.value === 'idle' ? refresh() : Promise.resolve();
    }

    /** 刷新健康状态，支持去重与 AbortSignal 透传。 */
    function refresh(options: HealthRefreshOptions = {}): Promise<void> {
      if (!options.force && status.value === 'success') {
        return Promise.resolve();
      }
      if (inFlight) {
        return inFlight;
      }

      status.value = 'loading';
      error.value = null;
      const requestOptions: RequestOptions = options.signal ? { signal: options.signal } : {};

      inFlight = client
        .health(requestOptions)
        .then((nextData) => {
          data.value = nextData;
          requestIdValue.value = getRequestId();
          status.value = 'success';
        })
        .catch((cause: unknown) => {
          error.value = toHealthError(cause);
          requestIdValue.value = null;
          status.value = 'error';
        })
        .finally(() => {
          inFlight = undefined;
        });

      return inFlight;
    }

    /** 重置全部共享健康检查状态。 */
    function reset(): void {
      status.value = 'idle';
      data.value = null;
      requestIdValue.value = null;
      error.value = null;
    }

    return {
      status,
      data,
      error,
      isLoading,
      isReady,
      service,
      requestId,
      ensureLoaded,
      refresh,
      reset,
    };
  });
}

export const useHealthStore = createHealthStore(webSdk.system);

/** 将未知异常规整为标准 ApiError。 */
function toHealthError(cause: unknown): ApiError {
  if (cause instanceof ApiError) {
    return cause;
  }
  return new ApiError({
    message: cause instanceof Error ? cause.message : 'Unable to load user API health.',
    kind: 'network',
    httpStatus: 0,
    code: 'HEALTH_REQUEST_FAILED',
    requestId: '',
  });
}
