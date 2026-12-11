import type { components } from './generated';

export type HealthResponse = components['schemas']['HealthResponse'];
export type HealthData = HealthResponse['data'];

export interface PublicClientOptions {
  baseUrl: string;
  fetcher?: typeof fetch;
  createRequestId?: () => string;
}

export interface PublicRequestOptions {
  signal?: AbortSignal;
}

export interface PublicApiClient {
  getHealth(options?: PublicRequestOptions): Promise<HealthResponse>;
}
