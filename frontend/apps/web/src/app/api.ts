import { createPublicClient } from '@project/api-client';

export function createWebApi(
  baseUrl = import.meta.env.VITE_API_BASE_URL ?? 'http://localhost:8000',
) {
  return createPublicClient({ baseUrl });
}

export const publicApi = createWebApi();
