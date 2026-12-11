import { createPublicTransport } from './transport';
import type { PublicClientOptions, PublicApiClient, HealthResponse } from './types';

export function createPublicClient(options: PublicClientOptions): PublicApiClient {
  const request = createPublicTransport(options);
  return Object.freeze({
    getHealth: (requestOptions = {}) => request<HealthResponse>('/api/v1/health', requestOptions),
  });
}
