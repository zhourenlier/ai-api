import { mount } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import HomeMobileView from '../src/modules/home/mobile/HomeMobileView.vue';
import HomePcView from '../src/modules/home/pc/HomePcView.vue';
import { hydrateProductContextFromStorage } from '../src/shared/product/product-context';

const health = vi.hoisted(() => ({
  status: 'idle' as 'idle' | 'loading' | 'success' | 'error',
  isLoading: false,
  isReady: false,
  service: null as string | null,
  requestId: null as string | null,
  error: null as Error | null,
  ensureLoaded: vi.fn<() => Promise<void>>(),
  refresh: vi.fn<() => Promise<void>>(),
}));

vi.mock('../src/modules/home/shared/health', () => ({
  useHealthStore: () => health,
}));

const global = {
  stubs: {
    RouterLink: {
      props: ['to'],
      template: '<a :href="to"><slot /></a>',
    },
  },
};

beforeEach(() => {
  window.localStorage?.clear();
  setActivePinia(createPinia());
  hydrateProductContextFromStorage();
  health.status = 'idle';
  health.isLoading = false;
  health.isReady = false;
  health.service = null;
  health.requestId = null;
  health.error = null;
  health.ensureLoaded.mockReset().mockResolvedValue();
  health.refresh.mockReset().mockResolvedValue();
});

describe('Web terminal home views', () => {
  it.each([
    ['PC', HomePcView, '正在连接用户服务', '.pc-home__retry'],
    ['Mobile', HomeMobileView, '正在检查服务', '.mobile-home__retry'],
  ])(
    'renders the %s loading state and starts one shared health load',
    async (_name, view, title, retrySelector) => {
      health.status = 'loading';
      health.isLoading = true;

      const wrapper = mount(view, { global });

      expect(wrapper.text()).toContain(title);
      expect(wrapper.text()).toContain('检查中');
      expect(wrapper.text()).toContain('test');
      expect(health.ensureLoaded).toHaveBeenCalledOnce();
      expect(wrapper.find(retrySelector).exists()).toBe(false);
    },
  );

  it.each([
    ['PC', HomePcView, '用户服务连接正常', '.pc-home__retry'],
    ['Mobile', HomeMobileView, '服务可用', '.mobile-home__retry'],
  ])('renders the %s success state and request id', async (_name, view, title, retrySelector) => {
    health.status = 'success';
    health.isReady = true;
    health.service = 'api';
    health.requestId = 'successful-request';

    const wrapper = mount(view, { global });

    expect(wrapper.text()).toContain(title);
    expect(wrapper.text()).toContain('api');
    expect(wrapper.text()).toContain('successful-request');
    await wrapper.get(retrySelector).trigger('click');
    expect(health.refresh).toHaveBeenCalledWith({ force: true });
  });

  it.each([
    ['PC', HomePcView, '暂时无法连接用户服务', '.pc-home__retry'],
    ['Mobile', HomeMobileView, '连接暂不可用', '.mobile-home__retry'],
  ])('renders the %s retryable error state', async (_name, view, title, retrySelector) => {
    health.status = 'error';
    health.error = new Error('service unavailable');
    health.requestId = 'failed-request';

    const wrapper = mount(view, { global });

    expect(wrapper.text()).toContain(title);
    expect(wrapper.text()).toContain('service unavailable');
    expect(wrapper.text()).toContain('failed-request');
    await wrapper.get(retrySelector).trigger('click');
    expect(health.refresh).toHaveBeenCalledWith({ force: true });
  });
});
