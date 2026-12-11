import type { Router } from 'vue-router';
import type { AdminSessionStore } from '../modules/auth/session';
import { ADMIN_ROUTE_MANIFEST } from '../navigation/admin-route-manifest';
import { resolveAdminRouteAccess } from './access';
import { safeRedirect } from './redirect';

export function installAdminGuards(router: Router, session: AdminSessionStore) {
  router.beforeEach(async (to) => {
    if (
      to.meta.requiresAuth ||
      (to.name === ADMIN_ROUTE_MANIFEST.login.name && session.accessToken)
    ) {
      await session.restore();
    }

    if (to.meta.requiresAuth) {
      if (session.status === 'guest') {
        return {
          name: ADMIN_ROUTE_MANIFEST.login.name,
          query: { redirect: to.fullPath },
        };
      }
      if (
        session.status === 'authenticated' &&
        resolveAdminRouteAccess(session, to.meta.requiredPermissions ?? [])
      ) {
        return { name: ADMIN_ROUTE_MANIFEST.forbidden.name };
      }
    }

    if (to.name === ADMIN_ROUTE_MANIFEST.login.name && session.status === 'authenticated') {
      return safeRedirect(to.query.redirect);
    }

    return true;
  });
}
