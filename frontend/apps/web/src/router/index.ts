import { createRouter, createWebHistory } from 'vue-router';
import ResponsiveRouteView from '../shared/device/ResponsiveRouteView.vue';
import { assertRoutePairs, webRouteDefinitions, type WebRouteDefinition } from './routes';

assertRoutePairs();

export function createWebRouter(base = import.meta.env.BASE_URL) {
  return createRouter({
    history: createWebHistory(base),
    routes: webRouteDefinitions.map((definition) => ({
      name: definition.name,
      path: definition.path,
      component: ResponsiveRouteView,
      props: { definition },
      meta: { webRouteDefinition: definition },
    })),
  });
}

const router = createWebRouter();

export function getRouteDefinition(name: string): WebRouteDefinition | undefined {
  return webRouteDefinitions.find((definition) => definition.name === name);
}

export default router;
