import { onScopeDispose, shallowRef, watch, type Component } from 'vue';
import type { WebRouteDefinition } from '../../router/routes';
import { useDeviceKind } from './device';

/** Latest view wins; rejected loaders retain the current view and follow Vue error handling. */
export function useResponsiveView(definition: () => WebRouteDefinition) {
  const { deviceKind } = useDeviceKind();
  const activeView = shallowRef<Component>();
  let loadVersion = 0;
  onScopeDispose(() => {
    loadVersion += 1;
  });
  watch(
    [deviceKind, definition] as const,
    async ([kind, route]) => {
      const version = ++loadVersion;
      const { default: view } = await route[kind]();
      if (version === loadVersion) activeView.value = view;
    },
    { immediate: true },
  );
  return activeView;
}
