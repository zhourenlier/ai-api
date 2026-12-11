import { ADMIN_ROUTE_MANIFEST } from '../navigation/admin-route-manifest';

export function safeRedirect(value: unknown) {
  return typeof value === 'string' && value.startsWith('/') && !value.startsWith('//')
    ? value
    : ADMIN_ROUTE_MANIFEST.dashboard.path;
}
