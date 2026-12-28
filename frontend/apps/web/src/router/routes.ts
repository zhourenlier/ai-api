import type { Component } from 'vue';

export type WebViewLoader = () => Promise<{ default: Component }>;

export interface WebRouteDefinition {
  name: string;
  path: string;
  pc: WebViewLoader;
  mobile: WebViewLoader;
}

export const webRouteDefinitions: readonly WebRouteDefinition[] = [
  {
    name: 'home',
    path: '/',
    pc: () => import('../modules/home/pc/HomePcView.vue'),
    mobile: () => import('../modules/home/mobile/HomeMobileView.vue'),
  },
  {
    name: 'commerce',
    path: '/commerce',
    pc: () => import('../modules/commerce/pc/CommercePcView.vue'),
    mobile: () => import('../modules/commerce/mobile/CommerceMobileView.vue'),
  },
  {
    name: 'not-found',
    path: '/:pathMatch(.*)*',
    pc: () => import('../modules/not-found/pc/NotFoundPcView.vue'),
    mobile: () => import('../modules/not-found/mobile/NotFoundMobileView.vue'),
  },
];

/** Throws before router creation when a route violates the two-view delivery contract. */
export function assertRoutePairs(
  routes: readonly WebRouteDefinition[] = webRouteDefinitions,
): void {
  const names = new Set<string>();
  const paths = new Set<string>();

  for (const route of routes) {
    if (!route.name || !route.path || !route.pc || !route.mobile) {
      throw new Error(
        `Web route ${route.name || route.path || '(unnamed)'} must provide PC and Mobile views.`,
      );
    }

    if (names.has(route.name) || paths.has(route.path)) {
      throw new Error(`Web route ${route.name} duplicates a route name or path.`);
    }

    names.add(route.name);
    paths.add(route.path);
  }
}
