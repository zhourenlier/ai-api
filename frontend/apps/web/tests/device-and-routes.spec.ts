import { describe, expect, it, vi } from 'vitest';
import {
  createDeviceResolver,
  isMobileUserAgent,
  resolveDeviceKind,
  type DeviceEventSource,
} from '../src/shared/device/device';
import {
  assertRoutePairs,
  webRouteDefinitions,
  type WebRouteDefinition,
} from '../src/router/routes';

interface FakeDeviceSource {
  source: DeviceEventSource;
  emit(type: 'resize' | 'orientationchange'): void;
  listenerCount(type: 'resize' | 'orientationchange'): number;
  setWidth(width: number): void;
}

function createDeviceSource(options: {
  width: number;
  userAgent?: string;
  platform?: string;
  maxTouchPoints?: number;
}): FakeDeviceSource {
  const listeners = {
    resize: new Set<EventListener>(),
    orientationchange: new Set<EventListener>(),
  };
  const source: DeviceEventSource = {
    innerWidth: options.width,
    navigator: {
      userAgent: options.userAgent ?? 'Mozilla/5.0 (Windows NT 10.0; Win64; x64)',
      platform: options.platform ?? 'Win32',
      maxTouchPoints: options.maxTouchPoints ?? 0,
    },
    addEventListener: (type, listener) => listeners[type].add(listener),
    removeEventListener: (type, listener) => listeners[type].delete(listener),
  };

  return {
    source,
    emit: (type) => {
      for (const listener of listeners[type]) listener(new Event(type));
    },
    listenerCount: (type) => listeners[type].size,
    setWidth: (width) => {
      source.innerWidth = width;
    },
  };
}

describe('Web terminal selection', () => {
  it('uses the documented 767/768 viewport boundary', () => {
    expect(resolveDeviceKind({ width: 767 })).toBe('mobile');
    expect(resolveDeviceKind({ width: 768 })).toBe('pc');
  });

  it('keeps wide mobile and tablet user agents on the Mobile view', () => {
    expect(
      resolveDeviceKind({
        width: 1024,
        userAgent: 'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) Mobile',
      }),
    ).toBe('mobile');
    expect(
      resolveDeviceKind({
        width: 1280,
        userAgent: 'Mozilla/5.0 (Linux; Android 15; Pixel Tablet) AppleWebKit/537.36',
      }),
    ).toBe('mobile');
  });

  it('detects iPadOS desktop mode without treating a touch desktop as Mobile', () => {
    expect(isMobileUserAgent('Mozilla/5.0 (Macintosh)', 'MacIntel', 5)).toBe(true);
    expect(
      resolveDeviceKind({
        width: 1440,
        userAgent: 'Mozilla/5.0 (Windows NT 10.0; Win64; x64)',
        platform: 'Win32',
        maxTouchPoints: 10,
      }),
    ).toBe('pc');
  });

  it('reacts to resize and orientation changes with one listener per event', () => {
    const fake = createDeviceSource({ width: 1024 });
    const resolver = createDeviceResolver(fake.source);

    expect(resolver.kind.value).toBe('pc');
    resolver.start();
    resolver.start();
    expect(fake.listenerCount('resize')).toBe(1);
    expect(fake.listenerCount('orientationchange')).toBe(1);

    fake.setWidth(375);
    fake.emit('resize');
    expect(resolver.kind.value).toBe('mobile');

    fake.setWidth(900);
    fake.emit('orientationchange');
    expect(resolver.kind.value).toBe('pc');

    resolver.stop();
    expect(fake.listenerCount('resize')).toBe(0);
    expect(fake.listenerCount('orientationchange')).toBe(0);
  });

  it('supports an explicit refresh and a non-browser fallback', () => {
    const fake = createDeviceSource({ width: 820, userAgent: 'Mozilla/5.0 (iPad) Mobile' });
    const resolver = createDeviceResolver(fake.source);
    expect(resolver.kind.value).toBe('mobile');

    fake.setWidth(1440);
    expect(resolver.refresh()).toBe('mobile');
    expect(createDeviceResolver(undefined).kind.value).toBe('pc');
  });
});

describe('Web route view pairs', () => {
  it('registers a PC and Mobile loader for every route', () => {
    expect(() => assertRoutePairs(webRouteDefinitions)).not.toThrow();
    expect(webRouteDefinitions.length).toBeGreaterThan(0);
    for (const route of webRouteDefinitions) {
      expect(route.name).toBeTruthy();
      expect(route.path).toBeTruthy();
      expect(route.pc).toEqual(expect.any(Function));
      expect(route.mobile).toEqual(expect.any(Function));
    }
  });

  it('rejects a missing terminal view before router creation', () => {
    const missingMobile = [
      {
        name: 'incomplete',
        path: '/incomplete',
        pc: vi.fn(),
      },
    ] as unknown as readonly WebRouteDefinition[];

    expect(() => assertRoutePairs(missingMobile)).toThrow(/must provide PC and Mobile views/);
  });

  it.each([
    [
      'duplicate name',
      [
        { name: 'same', path: '/one', pc: vi.fn(), mobile: vi.fn() },
        { name: 'same', path: '/two', pc: vi.fn(), mobile: vi.fn() },
      ],
    ],
    [
      'duplicate path',
      [
        { name: 'one', path: '/same', pc: vi.fn(), mobile: vi.fn() },
        { name: 'two', path: '/same', pc: vi.fn(), mobile: vi.fn() },
      ],
    ],
  ])('rejects a $0', (_name, routes) => {
    expect(() => assertRoutePairs(routes as readonly WebRouteDefinition[])).toThrow(/duplicates/);
  });
});
