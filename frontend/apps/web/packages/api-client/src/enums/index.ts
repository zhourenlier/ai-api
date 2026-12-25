/**
 * 模块说明：Web 客户端 SDK 公共业务枚举与中文展示映射，与后端 server/model 共享枚举保持一致。
 */
import type { DeviceOsType, PlanDurationUnit, PlanType, SourceEventType } from '../types';

/** 产品用户账号状态编码（0=停用，1=正常，2=已注销）。 */
export const USER_STATUS = {
  DISABLED: 0,
  ENABLED: 1,
  CANCELLED: 2,
} as const;

/** 操作系统平台编码（0~6）。 */
export const DEVICE_OS = {
  UNKNOWN: 0,
  ANDROID: 1,
  IOS: 2,
  HARMONY: 3,
  WINDOWS: 4,
  MACOS: 5,
  WEB: 6,
} as const;

/** 推广渠道闭环事件编码（1~10）。 */
export const SOURCE_EVENT = {
  VISIT: 1,
  DOWNLOAD: 2,
  PREINSTALL: 3,
  INSTALL: 4,
  INSTALL_FAIL: 5,
  ONLINE: 6,
  LOGIN: 7,
  ORDER: 8,
  BUY: 9,
  UNINSTALL: 10,
} as const;

/** 推广渠道事件中文选项列表。 */
export const SOURCE_EVENT_OPTIONS: ReadonlyArray<{ label: string; value: SourceEventType }> = [
  { label: '1 - 访问 (visit)', value: 1 },
  { label: '2 - 下载 (download)', value: 2 },
  { label: '3 - 启动安装 (preinstall)', value: 3 },
  { label: '4 - 安装成功 (install)', value: 4 },
  { label: '5 - 安装失败 (install_fail)', value: 5 },
  { label: '6 - 上线活跃 (online)', value: 6 },
  { label: '7 - 用户登录 (login)', value: 7 },
  { label: '8 - 创建订单 (order)', value: 8 },
  { label: '9 - 购买支付 (buy)', value: 9 },
  { label: '10 - 卸载 (uninstall)', value: 10 },
];

/** 套餐类型编码（1=会员套餐，2=积分套餐）。 */
export const PLAN_TYPE: Readonly<{ MEMBERSHIP: PlanType; POINTS: PlanType }> = {
  MEMBERSHIP: 1,
  POINTS: 2,
};

/** 套餐类型中文标签映射。 */
export const PLAN_TYPE_LABELS: Readonly<Record<PlanType, string>> = {
  1: '会员套餐',
  2: '积分套餐',
};

/** 会员套餐授权时长单位编码。 */
export const PLAN_DURATION_UNIT: Readonly<Record<string, PlanDurationUnit>> = {
  DAY: 'day',
  MONTH: 'month',
  YEAR: 'year',
  LIFETIME: 'lifetime',
};

/** 格式化操作系统枚举中文名称。 */
export function formatDeviceOs(os: DeviceOsType | number): string {
  switch (os) {
    case DEVICE_OS.ANDROID:
      return 'Android';
    case DEVICE_OS.IOS:
      return 'iOS';
    case DEVICE_OS.HARMONY:
      return 'HarmonyOS';
    case DEVICE_OS.WINDOWS:
      return 'Windows';
    case DEVICE_OS.MACOS:
      return 'macOS';
    case DEVICE_OS.WEB:
      return 'Web';
    default:
      return '未知';
  }
}
