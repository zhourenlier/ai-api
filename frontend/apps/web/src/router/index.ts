/**
 * 模块说明：Web 路由工厂与全局前置守卫，负责双端视图配对校验及 URL product_key 缓存同步。
 */
import { createRouter, createWebHistory } from 'vue-router';
import ResponsiveRouteView from '../shared/device/ResponsiveRouteView.vue';
import { syncProductKeyFromQuery } from '../shared/product/product-context';
import { assertRoutePairs, webRouteDefinitions, type WebRouteDefinition } from './routes';

assertRoutePairs();

/** 创建 Web 路由实例，并在每次路由导航前将 URL 中传入的 product_key 持久化到浏览器缓存。 */
export function createWebRouter(base = import.meta.env.BASE_URL) {
  const instance = createRouter({
    history: createWebHistory(base),
    routes: webRouteDefinitions.map((definition) => ({
      name: definition.name,
      path: definition.path,
      component: ResponsiveRouteView,
      props: { definition },
      meta: { webRouteDefinition: definition },
    })),
  });

  if (typeof instance?.beforeEach === 'function') {
    instance.beforeEach((to) => {
      syncProductKeyFromQuery(to.query);
    });
  }

  return instance;
}

const router = createWebRouter();

/** 按路由名称检索对应的 PC/Mobile 双端视图定义。 */
export function getRouteDefinition(name: string): WebRouteDefinition | undefined {
  return webRouteDefinitions.find((definition) => definition.name === name);
}

export default router;
