import { mount } from '@vue/test-utils';
import { afterEach, describe, expect, it, vi } from 'vitest';
import adminGlobalStyles from '../src/styles/global.css?raw';
import PcOnlyGate from '../src/layouts/PcOnlyGate.vue';

interface MatchMediaController {
  matchMedia: typeof window.matchMedia;
  emit(matches: boolean): void;
  removed(): number;
}

function matchMediaController(initialMatches: boolean): MatchMediaController {
  let matches = initialMatches;
  const listeners = new Set<(event: MediaQueryListEvent) => void>();
  let removed = 0;
  const media = {
    get matches() {
      return matches;
    },
    media: '(max-width: 1023px)',
    onchange: null,
    addEventListener: (_type: string, listener: (event: MediaQueryListEvent) => void) => {
      listeners.add(listener);
    },
    removeEventListener: (_type: string, listener: (event: MediaQueryListEvent) => void) => {
      removed += 1;
      listeners.delete(listener);
    },
    addListener: vi.fn(),
    removeListener: vi.fn(),
    dispatchEvent: vi.fn(),
  } as unknown as MediaQueryList;

  return {
    matchMedia: vi.fn(() => media),
    emit: (nextMatches) => {
      matches = nextMatches;
      for (const listener of listeners) {
        listener({ matches } as MediaQueryListEvent);
      }
    },
    removed: () => removed,
  };
}

afterEach(() => {
  vi.restoreAllMocks();
});

describe('Admin PC-only gate', () => {
  it('does not force the unsupported viewport to a 1024px document width', () => {
    expect(adminGlobalStyles).not.toMatch(/min-width\s*:\s*1024px/);
  });

  it('renders protected Admin content at 1024px and wider', () => {
    const controller = matchMediaController(false);
    vi.stubGlobal('matchMedia', controller.matchMedia);

    const wrapper = mount(PcOnlyGate, {
      slots: { default: '<section data-testid="admin-content">Admin content</section>' },
      global: {
        stubs: {
          ElResult: {
            props: ['title', 'subTitle'],
            template: '<section>{{ title }} {{ subTitle }}</section>',
          },
        },
      },
    });

    expect(wrapper.get('[data-testid="admin-content"]').text()).toBe('Admin content');
    expect(wrapper.text()).not.toContain('请在电脑上访问后台管理');
  });

  it('blocks Admin content below 1024px and reacts to media changes', async () => {
    const controller = matchMediaController(true);
    vi.stubGlobal('matchMedia', controller.matchMedia);
    const wrapper = mount(PcOnlyGate, {
      slots: { default: '<section data-testid="admin-content">Admin content</section>' },
      global: {
        stubs: {
          ElResult: {
            props: ['title', 'subTitle'],
            template: '<section>{{ title }} {{ subTitle }}</section>',
          },
        },
      },
    });

    expect(wrapper.find('[data-testid="admin-content"]').exists()).toBe(false);
    expect(wrapper.text()).toContain('请在电脑上访问后台管理');
    expect(wrapper.text()).toContain('1024px');

    controller.emit(false);
    await wrapper.vm.$nextTick();
    expect(wrapper.get('[data-testid="admin-content"]').text()).toBe('Admin content');

    wrapper.unmount();
    expect(controller.removed()).toBe(1);
  });
});
