import { describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  historyFactory: vi.fn(() => ({})),
}));

vi.mock('vue-router', () => ({
  createRouter: vi.fn((options) => options),
  createWebHistory: mocks.historyFactory,
}));

vi.mock('../src/shared/device/ResponsiveRouteView.vue', () => ({
  default: { template: '<div />' },
}));

import { createWebRouter } from '../src/router';

describe('Web router base', () => {
  it('passes a non-root deployment base to web history', () => {
    createWebRouter('/customer-portal/');

    expect(mocks.historyFactory).toHaveBeenCalledWith('/customer-portal/');
  });
});
