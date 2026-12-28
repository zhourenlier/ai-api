/**
 * 模块说明：会员套餐独立管理页面状态装配（复用 usePlanCrudPage 公共逻辑并绑定会员权益字段）。
 */
import type {
  AdminMembershipPlan,
  AdminMembershipPlanCreateInput,
  PlanDurationUnit,
} from '@project/api-client';
import { useAdminApi } from '../../app/services';
import { usePlanCrudPage } from './usePlanCrudPage';

/** 会员套餐专属权益表单状态。 */
export interface MembershipInfoFormState {
  version: 1 | 2 | 3 | 4;
  level: number;
  durationUnit: PlanDurationUnit;
  durationValue: number;
  grantBonusPoints: boolean;
  bonusPoints: number;
}

/** 构造新建会员套餐的默认权益表单。 */
function createDefaultMembershipInfoForm(): MembershipInfoFormState {
  return {
    version: 1,
    level: 1,
    durationUnit: 'month',
    durationValue: 1,
    grantBonusPoints: false,
    bonusPoints: 0,
  };
}

/** 组装会员套餐管理页状态、筛选、弹窗与 CRUD 方法。 */
export function useMembershipPlansPage() {
  const api = useAdminApi();
  return usePlanCrudPage<
    AdminMembershipPlan,
    MembershipInfoFormState,
    AdminMembershipPlanCreateInput
  >({
    label: '会员套餐',
    createDefaultInfo: createDefaultMembershipInfoForm,
    extractInfo: (row) => ({
      version: (row.planInfo.version ?? 1) as 1 | 2 | 3 | 4,
      level: row.planInfo.level ?? 1,
      durationUnit: row.planInfo.durationUnit,
      durationValue: row.planInfo.durationValue,
      grantBonusPoints: row.planInfo.bonusPoints > 0,
      bonusPoints: row.planInfo.bonusPoints,
    }),
    buildPayload: (base, info) => ({
      ...base,
      planInfo: {
        version: info.version,
        level: info.level,
        durationUnit: info.durationUnit,
        durationValue: info.durationUnit === 'lifetime' ? 0 : info.durationValue,
        bonusPoints: info.grantBonusPoints ? info.bonusPoints : 0,
      },
    }),
    list: (query) => api.listMembershipPlans(query),
    create: (payload) => api.createMembershipPlan(payload),
    update: (id, payload) => api.updateMembershipPlan(id, payload),
    updateStatus: (id, status) => api.updateMembershipPlan(id, { status }),
    remove: (id) => api.deleteMembershipPlan(id),
  });
}
