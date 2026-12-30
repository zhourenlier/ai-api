/**
 * 模块说明：管理后台会员积分手动发放、手动核减/冲正及活动积分规则设置弹窗的组合式状态与提交逻辑。
 */
import { ElMessage } from 'element-plus';
import { reactive, ref } from 'vue';
import type { AdminPointSetting, AdminUserPointsDetail } from '@project/api-client';
import { useAdminApi } from '../../app/services';

export interface PointAdjustDialogsOptions {
  getInspectUserId: () => string;
  onError: (err: unknown) => void;
  onMutated: (userId: number, detail: AdminUserPointsDetail) => Promise<void>;
}

/** 组装手动发放积分、手动核减/冲正积分与活动积分全局规则弹窗状态及提交方法。 */
export function usePointAdjustDialogs(options: PointAdjustDialogsOptions) {
  const adminApi = useAdminApi();

  const grantVisible = ref(false);
  const grantSubmitting = ref(false);
  const grantForm = reactive({
    userId: 1,
    pointType: 1 as 1 | 2,
    bizType: 3 as 1 | 2 | 3 | 4,
    points: 10,
    expireDays: 30,
    remark: '',
  });

  const deductVisible = ref(false);
  const deductSubmitting = ref(false);
  const deductForm = reactive({
    userId: 1,
    points: 10,
    allowPartial: false,
    remark: '',
  });

  const settingVisible = ref(false);
  const settingSubmitting = ref(false);
  const settingForm = reactive<AdminPointSetting>({
    activityMaxPoints: 1000,
    activityExpireDays: 30,
  });

  /** 打开手动发放积分弹窗。 */
  function openGrantDialog() {
    const uid = Number(options.getInspectUserId());
    grantForm.userId = Number.isInteger(uid) && uid > 0 ? uid : 1;
    grantForm.pointType = 1;
    grantForm.bizType = 3;
    grantForm.points = 10;
    grantForm.expireDays = 30;
    grantForm.remark = '';
    grantVisible.value = true;
  }

  /** 提交管理员手动发分请求并刷新流水与用户详情。 */
  async function submitGrant() {
    if (!Number.isInteger(grantForm.userId) || grantForm.userId <= 0) {
      ElMessage.warning('请输入有效的正整数目标用户 ID');
      return;
    }
    if (
      typeof grantForm.points !== 'number' ||
      !Number.isFinite(grantForm.points) ||
      grantForm.points < 0.01
    ) {
      ElMessage.warning('发放积分必须大于等于 0.01');
      return;
    }
    if (
      grantForm.pointType === 2 &&
      grantForm.bizType !== 4 &&
      (!Number.isInteger(grantForm.expireDays) || grantForm.expireDays <= 0)
    ) {
      ElMessage.warning('普通临时积分必须指定大于 0 的有效天数');
      return;
    }
    grantSubmitting.value = true;
    options.onError(null);
    try {
      const res = await adminApi.grantUserPoints({
        userId: grantForm.userId,
        pointType: grantForm.bizType === 4 ? 2 : grantForm.pointType,
        bizType: grantForm.bizType,
        points: grantForm.points,
        expireDays: grantForm.pointType === 2 && grantForm.bizType !== 4 ? grantForm.expireDays : 0,
        remark: grantForm.remark.trim(),
      });
      ElMessage.success(`发分成功，实际入账 ${res.actualPoints} 积分`);
      grantVisible.value = false;
      await options.onMutated(grantForm.userId, res.userPoints);
    } catch (err) {
      options.onError(err);
    } finally {
      grantSubmitting.value = false;
    }
  }

  /** 打开管理员手动核减/冲正积分弹窗。 */
  function openDeductDialog() {
    const uid = Number(options.getInspectUserId());
    deductForm.userId = Number.isInteger(uid) && uid > 0 ? uid : 1;
    deductForm.points = 10;
    deductForm.allowPartial = false;
    deductForm.remark = '';
    deductVisible.value = true;
  }

  /** 提交管理员手动核减/冲正积分请求并刷新用户详情与当前列表。 */
  async function submitDeduct() {
    if (!Number.isInteger(deductForm.userId) || deductForm.userId <= 0) {
      ElMessage.warning('请输入有效的正整数目标用户 ID');
      return;
    }
    if (
      typeof deductForm.points !== 'number' ||
      !Number.isFinite(deductForm.points) ||
      deductForm.points < 0.01
    ) {
      ElMessage.warning('核减积分必须大于等于 0.01');
      return;
    }
    if (!deductForm.remark.trim()) {
      ElMessage.warning('手动核减积分必须填写原因备注');
      return;
    }
    deductSubmitting.value = true;
    options.onError(null);
    try {
      const res = await adminApi.deductUserPoints({
        userId: deductForm.userId,
        points: deductForm.points,
        allowPartial: deductForm.allowPartial,
        remark: deductForm.remark.trim(),
      });
      ElMessage.success(`核减成功，实际扣除 ${res.actualPoints} 积分（单号 ${res.opNo}）`);
      deductVisible.value = false;
      await options.onMutated(deductForm.userId, res.userPoints);
    } catch (err) {
      options.onError(err);
    } finally {
      deductSubmitting.value = false;
    }
  }

  /** 打开活动积分上限与有效天数设置弹窗并读取当前配置。 */
  async function openSettingDialog() {
    settingVisible.value = true;
    options.onError(null);
    try {
      const data = await adminApi.getPointsSetting();
      settingForm.activityMaxPoints = data.activityMaxPoints;
      settingForm.activityExpireDays = data.activityExpireDays;
    } catch (err) {
      options.onError(err);
    }
  }

  /** 保存当前产品的活动积分上限与有效天数配置。 */
  async function submitSetting() {
    settingSubmitting.value = true;
    options.onError(null);
    try {
      await adminApi.updatePointsSetting({
        activityMaxPoints: settingForm.activityMaxPoints,
        activityExpireDays: settingForm.activityExpireDays,
      });
      ElMessage.success('活动积分规则已保存');
      settingVisible.value = false;
    } catch (err) {
      options.onError(err);
    } finally {
      settingSubmitting.value = false;
    }
  }

  return {
    grantVisible,
    grantSubmitting,
    grantForm,
    deductVisible,
    deductSubmitting,
    deductForm,
    settingVisible,
    settingSubmitting,
    settingForm,
    openGrantDialog,
    submitGrant,
    openDeductDialog,
    submitDeduct,
    openSettingDialog,
    submitSetting,
  };
}
