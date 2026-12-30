/**
 * 模块说明：积分套餐独立管理页面状态装配（复用 usePlanCrudPage 公共逻辑并绑定积分权益字段）。
 */
import type { AdminPointsPlan, AdminPointsPlanCreateInput } from '@project/api-client';
import { useAdminApi } from '../../app/services';
import { usePlanCrudPage } from './usePlanCrudPage';

/** 积分套餐专属权益表单状态（支持为赠送积分设置独立有效天数，如买永久分送 7 天临时分）。 */
export interface PointsInfoFormState {
  points: number;
  bonusPoints: number;
  expireDays: number;
  separateBonusExpire: boolean;
  bonusExpireDays: number;
}

/** 构造新建积分套餐的默认权益表单。 */
function createDefaultPointsInfoForm(): PointsInfoFormState {
  return {
    points: 100,
    bonusPoints: 0,
    expireDays: 0,
    separateBonusExpire: false,
    bonusExpireDays: 7,
  };
}

/** 组装积分套餐管理页状态、筛选、弹窗与 CRUD 方法。 */
export function usePointsPlansPage() {
  const api = useAdminApi();
  return usePlanCrudPage<AdminPointsPlan, PointsInfoFormState, AdminPointsPlanCreateInput>({
    label: '积分套餐',
    createDefaultInfo: createDefaultPointsInfoForm,
    extractInfo: (row) => {
      const hasSeparate =
        row.planInfo.bonusExpireDays !== undefined && row.planInfo.bonusExpireDays !== null;
      return {
        points: row.planInfo.points,
        bonusPoints: row.planInfo.bonusPoints,
        expireDays: row.planInfo.expireDays,
        separateBonusExpire: hasSeparate,
        bonusExpireDays: hasSeparate ? Number(row.planInfo.bonusExpireDays) : 7,
      };
    },
    buildPayload: (base, info) => ({
      ...base,
      planInfo: {
        points: info.points,
        bonusPoints: info.bonusPoints,
        expireDays: info.expireDays,
        ...(info.bonusPoints > 0 && info.separateBonusExpire
          ? { bonusExpireDays: info.bonusExpireDays }
          : {}),
      },
    }),
    list: (query) => api.listPointsPlans(query),
    create: (payload) => api.createPointsPlan(payload),
    update: (id, payload) => api.updatePointsPlan(id, payload),
    updateStatus: (id, status) => api.updatePointsPlan(id, { status }),
    remove: (id) => api.deletePointsPlan(id),
  });
}
