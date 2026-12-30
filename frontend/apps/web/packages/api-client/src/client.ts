/**
 * 模块说明：Web 客户端 SDK 顶层工厂，组装平台适配器、会话管理器、只读传输层与按域划分的业务模块。
 */
import { createTransport } from './core/transport';
import { createAuthModule, type AuthModule } from './modules/auth';
import { createCaptchaModule, type CaptchaModule } from './modules/captcha';
import { createCouponModule, type CouponModule } from './modules/coupon';
import { createEventModule, type EventModule } from './modules/event';
import { createMembershipModule, type MembershipModule } from './modules/membership';
import { createOAuthModule, type OAuthModule } from './modules/oauth';
import { createOrderModule, type OrderModule } from './modules/order';
import { createPlanModule, type PlanModule } from './modules/plan';
import { createPointModule, type PointModule } from './modules/point';
import { createStorageModule, type StorageModule } from './modules/storage';
import { createSystemModule, type SystemModule } from './modules/system';
import { createUserModule, type UserModule } from './modules/user';
import { createBrowserPlatform } from './platform/browser';
import type { DeviceProvider } from './platform/types';
import { SessionManager } from './session/session-manager';
import type { CreateWebSdkOptions } from './types';

/** 可直接移植到浏览器、uni-app/小程序与 Node 环境的统一客户端 SDK 接口。 */
export interface WebSdk {
  readonly auth: AuthModule;
  readonly oauth: OAuthModule;
  readonly captcha: CaptchaModule;
  readonly user: UserModule;
  readonly storage: StorageModule;
  readonly event: EventModule;
  readonly plan: PlanModule;
  readonly coupon: CouponModule;
  readonly membership: MembershipModule;
  readonly point: PointModule;
  readonly order: OrderModule;
  readonly system: SystemModule;
  readonly session: SessionManager;
  readonly device: DeviceProvider;
  /** 初始产品会话从底层异步存储水合完成的 Promise（便于异步存储端初始化等待）。 */
  readonly ready: Promise<void>;
  getProductKey(): string;
  switchProduct(nextProductKey: string): Promise<void>;
  dispose(): void;
}

/** 创建零框架依赖、自管理双 Token 与设备标识的客户端 SDK 实例。 */
export function createWebSdk(options: CreateWebSdkOptions): WebSdk {
  const platform = options.platform ?? createBrowserPlatform();
  let internalProductKey = options.productKey?.trim() || '';

  const getProductKey = (): string => options.getProductKey?.()?.trim() || internalProductKey || '';

  const session = new SessionManager({
    platform,
    getProductKey,
    storagePrefix: options.sessionStoragePrefix,
    onSessionInvalid: options.onSessionInvalid,
  });

  const { request, performRefresh } = createTransport({
    baseUrl: options.baseUrl,
    platform,
    session,
    getProductKey,
    encryption: options.encryption,
    onMaintenance: options.onMaintenance,
    onResponse: options.onResponse,
  });

  const auth = createAuthModule(request, performRefresh, session, getProductKey);
  const oauth = createOAuthModule(request, session, getProductKey);
  const captcha = createCaptchaModule(request);
  const user = createUserModule(request, session, getProductKey);
  const storage = createStorageModule(request);
  const event = createEventModule(request);
  const plan = createPlanModule(request);
  const coupon = createCouponModule(request);
  const membership = createMembershipModule(request);
  const point = createPointModule(request);
  const order = createOrderModule(request);
  const system = createSystemModule(request);
  const ready = session.hydrate(getProductKey()).then(() => undefined);

  return Object.freeze({
    auth,
    oauth,
    captcha,
    user,
    storage,
    event,
    plan,
    coupon,
    membership,
    point,
    order,
    system,
    session,
    device: platform.device,
    ready,
    getProductKey,
    switchProduct: async (nextProductKey: string) => {
      internalProductKey = nextProductKey.trim();
      await session.hydrate(internalProductKey);
    },
    dispose: () => {
      session.dispose();
    },
  });
}
