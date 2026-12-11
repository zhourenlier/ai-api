import { createApp, watch } from 'vue';
import { createPinia } from 'pinia';
import { installElementPlus } from './element-plus';
import AppRoot from './AppRoot.vue';
import { ADMIN_API_KEY, createAdminServices } from './services';
import { createAdminRouter } from '../router';
import '../styles/global.css';

export function mountAdminApplication() {
  const pinia = createPinia();
  const services = createAdminServices(pinia);
  const router = createAdminRouter(services.session);
  const app = createApp(AppRoot);

  installElementPlus(app);
  app.use(pinia).provide(ADMIN_API_KEY, services.api).use(router);

  watch(
    () => services.session.status,
    (status) => {
      if (status !== 'guest' || !router.currentRoute.value.meta.requiresAuth) return;
      void router.replace({
        name: 'login',
        query: { redirect: router.currentRoute.value.fullPath },
      });
    },
  );

  void router.isReady().then(() => app.mount('#app'));
}
