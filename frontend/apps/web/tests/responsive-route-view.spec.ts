import { mount, flushPromises } from '@vue/test-utils';
import { afterEach, describe, expect, it, vi } from 'vitest';
import ResponsiveRouteView from '../src/shared/device/ResponsiveRouteView.vue';
import type { WebRouteDefinition } from '../src/router/routes';
import { mockedDeviceKind } from './device-mock';

vi.mock('../src/shared/device/device', async () => {
  const { mockedDeviceKind: deviceKind } = await import('./device-mock');
  return {
    useDeviceKind: () => ({
      deviceKind,
      refreshDeviceKind: vi.fn(),
    }),
  };
});

const PcView = { template: '<section data-testid="pc-view">PC view</section>' };
const MobileView = { template: '<section data-testid="mobile-view">Mobile view</section>' };
const NotFoundPcView = {
  template: '<section data-testid="not-found-pc-view">Not found PC view</section>',
};
const definition: WebRouteDefinition = {
  name: 'test-route',
  path: '/test',
  pc: async () => ({ default: PcView }),
  mobile: async () => ({ default: MobileView }),
};
const notFoundDefinition: WebRouteDefinition = {
  name: 'not-found',
  path: '/:pathMatch(.*)*',
  pc: async () => ({ default: NotFoundPcView }),
  mobile: async () => ({ default: MobileView }),
};

afterEach(() => {
  mockedDeviceKind.value = 'pc';
  vi.clearAllMocks();
});

describe('Responsive route host', () => {
  it('keeps the latest device view when an older loader completes last', async () => {
    let resolvePc!: (value: { default: typeof PcView }) => void;
    const pending = new Promise<{ default: typeof PcView }>((resolve) => {
      resolvePc = resolve;
    });
    const wrapper = mount(ResponsiveRouteView, {
      props: { definition: { ...definition, pc: () => pending } },
    });
    mockedDeviceKind.value = 'mobile';
    await flushPromises();
    expect(wrapper.find('[data-testid="mobile-view"]').exists()).toBe(true);
    resolvePc({ default: PcView });
    await flushPromises();
    expect(wrapper.find('[data-testid="pc-view"]').exists()).toBe(false);
    expect(wrapper.find('[data-testid="mobile-view"]').exists()).toBe(true);
    wrapper.unmount();
  });

  it('preserves the current view on load failure and reports through Vue', async () => {
    const failure = new Error('chunk unavailable');
    const errorHandler = vi.fn();
    const wrapper = mount(ResponsiveRouteView, {
      props: { definition: { ...definition, mobile: () => Promise.reject(failure) } },
      global: { config: { errorHandler } },
    });
    await flushPromises();
    mockedDeviceKind.value = 'mobile';
    await flushPromises();
    expect(errorHandler.mock.calls[0]?.[0]).toBe(failure);
    expect(wrapper.find('[data-testid="pc-view"]').exists()).toBe(true);
    await wrapper.setProps({ definition });
    await flushPromises();
    expect(wrapper.find('[data-testid="mobile-view"]').exists()).toBe(true);
    wrapper.unmount();
  });
  it('switches only the terminal view when the device kind changes', async () => {
    const wrapper = mount(ResponsiveRouteView, { props: { definition } });
    await flushPromises();

    expect(wrapper.get('[data-testid="pc-view"]').text()).toBe('PC view');
    expect(wrapper.find('[data-testid="mobile-view"]').exists()).toBe(false);

    mockedDeviceKind.value = 'mobile';
    await wrapper.vm.$nextTick();
    await flushPromises();

    expect(wrapper.find('[data-testid="pc-view"]').exists()).toBe(false);
    expect(wrapper.get('[data-testid="mobile-view"]').text()).toBe('Mobile view');
  });

  it('does not mutate the route definition while switching', async () => {
    const snapshot = { ...definition };
    const wrapper = mount(ResponsiveRouteView, { props: { definition } });
    await flushPromises();

    mockedDeviceKind.value = 'mobile';
    await wrapper.vm.$nextTick();
    await flushPromises();

    expect(definition).toEqual(snapshot);
    wrapper.unmount();
  });

  it('loads the next route view when the route definition changes', async () => {
    const wrapper = mount(ResponsiveRouteView, { props: { definition } });
    await flushPromises();
    expect(wrapper.find('[data-testid="pc-view"]').exists()).toBe(true);

    await wrapper.setProps({ definition: notFoundDefinition });
    await flushPromises();

    expect(wrapper.find('[data-testid="pc-view"]').exists()).toBe(false);
    expect(wrapper.get('[data-testid="not-found-pc-view"]').text()).toBe('Not found PC view');
  });
});
