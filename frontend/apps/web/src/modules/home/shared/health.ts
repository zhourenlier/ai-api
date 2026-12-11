import { computed, ref } from 'vue';
import { defineStore } from 'pinia';
import {
  ApiError,
  type HealthResponse,
  type PublicApiClient,
  type PublicRequestOptions,
} from '@project/api-client';
import { publicApi } from '../../../app/api';

export type HealthStatus = 'idle' | 'loading' | 'success' | 'error';

export type HealthClient = Pick<PublicApiClient, 'getHealth'>;

export interface HealthRefreshOptions extends PublicRequestOptions {
  force?: boolean;
}

/** Creates the shared, presentation-free health state used by both terminal home views. */
export function createHealthStore(client: HealthClient) {
  return defineStore('web-health', () => {
    const status = ref<HealthStatus>('idle');
    const response = ref<HealthResponse | null>(null);
    const error = ref<ApiError | null>(null);
    let inFlight: Promise<void> | undefined;

    const isLoading = computed(() => status.value === 'loading');
    const isReady = computed(() => status.value === 'success');
    const service = computed(() => response.value?.data.service ?? null);
    const requestId = computed(() => response.value?.requestId ?? error.value?.requestId ?? null);

    function ensureLoaded(): Promise<void> {
      return status.value === 'idle' ? refresh() : Promise.resolve();
    }

    function refresh(options: HealthRefreshOptions = {}): Promise<void> {
      if (!options.force && status.value === 'success') {
        return Promise.resolve();
      }

      if (inFlight) {
        return inFlight;
      }

      status.value = 'loading';
      error.value = null;
      const requestOptions: PublicRequestOptions = options.signal ? { signal: options.signal } : {};

      inFlight = client
        .getHealth(requestOptions)
        .then((nextResponse) => {
          response.value = nextResponse;
          status.value = 'success';
        })
        .catch((cause: unknown) => {
          error.value = toHealthError(cause);
          status.value = 'error';
        })
        .finally(() => {
          inFlight = undefined;
        });

      return inFlight;
    }

    function reset(): void {
      status.value = 'idle';
      response.value = null;
      error.value = null;
    }

    return {
      status,
      response,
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

export const useHealthStore = createHealthStore(publicApi);

function toHealthError(cause: unknown): ApiError {
  if (cause instanceof ApiError) {
    return cause;
  }

  return new ApiError({
    message: cause instanceof Error ? cause.message : 'Unable to load user API health.',
    kind: 'network',
    httpStatus: 0,
    code: 'HEALTH_REQUEST_FAILED',
  });
}
