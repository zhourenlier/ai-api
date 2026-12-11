import { onBeforeUnmount, onMounted, readonly, ref, type Ref } from 'vue';

export type DeviceKind = 'pc' | 'mobile';

export interface DeviceEnvironment {
  width?: number;
  viewportWidth?: number;
  userAgent?: string;
  platform?: string;
  maxTouchPoints?: number;
}

export interface DeviceEventSource {
  innerWidth: number;
  navigator: Pick<Navigator, 'maxTouchPoints' | 'platform' | 'userAgent'>;
  addEventListener(type: 'resize' | 'orientationchange', listener: EventListener): void;
  removeEventListener(type: 'resize' | 'orientationchange', listener: EventListener): void;
}

export interface DeviceResolver {
  kind: Readonly<Ref<DeviceKind>>;
  refresh(): DeviceKind;
  start(): void;
  stop(): void;
}

const mobileOrTabletUserAgent =
  /android|iphone|ipad|ipod|blackberry|iemobile|windows phone|opera mini|mobile|tablet|playbook|kindle|silk/i;

/** Resolves display mode from the documented width-first and mobile/tablet UA policy. */
export function resolveDeviceKind(environment: DeviceEnvironment): DeviceKind {
  const width = environment.viewportWidth ?? environment.width ?? 1024;

  if (width < 768) {
    return 'mobile';
  }

  return isMobileUserAgent(
    environment.userAgent ?? '',
    environment.platform ?? '',
    environment.maxTouchPoints ?? 0,
  )
    ? 'mobile'
    : 'pc';
}

/** Detects phone/tablet UA markers, including iPadOS desktop-mode compatibility. */
export function isMobileUserAgent(userAgent: string, platform = '', maxTouchPoints = 0): boolean {
  return mobileOrTabletUserAgent.test(userAgent) || isIpadOsDesktopMode(platform, maxTouchPoints);
}

/** iPadOS can advertise a Mac platform while retaining multiple touch points. */
export function isIpadOsDesktopMode(platform: string, maxTouchPoints: number): boolean {
  return platform === 'MacIntel' && maxTouchPoints > 1;
}

export function createDeviceResolver(
  source: DeviceEventSource | undefined = browserWindow(),
): DeviceResolver {
  const kind = ref<DeviceKind>(source ? resolveDeviceKind(readEnvironment(source)) : 'pc');
  let listening = false;

  const refresh = (): DeviceKind => {
    if (source) {
      kind.value = resolveDeviceKind(readEnvironment(source));
    }

    return kind.value;
  };

  const listener: EventListener = () => {
    refresh();
  };

  return {
    kind: readonly(kind),
    refresh,
    start: () => {
      if (!source || listening) {
        return;
      }

      source.addEventListener('resize', listener);
      source.addEventListener('orientationchange', listener);
      listening = true;
    },
    stop: () => {
      if (!source || !listening) {
        return;
      }

      source.removeEventListener('resize', listener);
      source.removeEventListener('orientationchange', listener);
      listening = false;
    },
  };
}

let sharedResolver: DeviceResolver | undefined;
let sharedSubscribers = 0;

/** Shares one viewport listener across responsive route hosts without recreating application state. */
export function useDeviceKind(): {
  deviceKind: Readonly<Ref<DeviceKind>>;
  refreshDeviceKind: () => DeviceKind;
} {
  const resolver = getSharedResolver();

  onMounted(() => {
    sharedSubscribers += 1;
    resolver.start();
  });

  onBeforeUnmount(() => {
    sharedSubscribers = Math.max(0, sharedSubscribers - 1);
    if (sharedSubscribers === 0) {
      resolver.stop();
    }
  });

  return {
    deviceKind: resolver.kind,
    refreshDeviceKind: resolver.refresh,
  };
}

function getSharedResolver(): DeviceResolver {
  sharedResolver ??= createDeviceResolver();
  return sharedResolver;
}

function readEnvironment(source: DeviceEventSource): DeviceEnvironment {
  return {
    width: source.innerWidth,
    userAgent: source.navigator.userAgent,
    platform: source.navigator.platform,
    maxTouchPoints: source.navigator.maxTouchPoints,
  };
}

function browserWindow(): DeviceEventSource | undefined {
  return typeof window === 'undefined' ? undefined : window;
}
