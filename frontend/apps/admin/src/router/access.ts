import type { AdminSessionStore } from '../modules/auth/session';

export function resolveAdminRouteAccess(
  session: AdminSessionStore,
  requiredPermissions: readonly string[],
) {
  return session.hasPermissions(requiredPermissions) ? undefined : { name: 'forbidden' as const };
}
