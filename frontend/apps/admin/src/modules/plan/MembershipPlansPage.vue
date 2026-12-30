<script setup lang="ts">
import PlanCrudPageShell from './PlanCrudPageShell.vue';
import {
  MEMBERSHIP_VERSION_OPTIONS,
  PLAN_DURATION_UNIT_OPTIONS,
  formatMembershipDuration,
  formatMembershipVersion,
} from './plan-form';
import { useMembershipPlansPage } from './useMembershipPlansPage';

const crud = useMembershipPlansPage();
</script>

<template>
  <PlanCrudPageShell
    title="会员套餐"
    entity-label="会员套餐"
    benefit-column-label="会员权益"
    plan-info-section-title="会员套餐权益信息（planInfo）"
    permission-prefix="product.plan.membership"
    :crud="crud"
  >
    <template #benefit-column="{ row }">
      <div>
        {{ formatMembershipVersion(row.planInfo.version) }} ·
        {{ formatMembershipDuration(row.planInfo.durationUnit, row.planInfo.durationValue) }}
      </div>
      <div class="plan-meta">
        {{
          row.planInfo.bonusPoints > 0
            ? `额外赠送 ${row.planInfo.bonusPoints} 积分`
            : '不额外赠送积分'
        }}
      </div>
    </template>

    <template #plan-info-fields="{ infoForm }">
      <el-row :gutter="16">
        <el-col :span="8">
          <el-form-item label="会员版本" required>
            <el-select v-model="infoForm.version" style="width: 100%">
              <el-option
                v-for="opt in MEMBERSHIP_VERSION_OPTIONS"
                :key="opt.value"
                :label="opt.label"
                :value="opt.value"
              />
            </el-select>
          </el-form-item>
        </el-col>
        <el-col :span="8">
          <el-form-item label="时长单位" required>
            <el-select v-model="infoForm.durationUnit" style="width: 100%">
              <el-option
                v-for="opt in PLAN_DURATION_UNIT_OPTIONS"
                :key="opt.value"
                :label="opt.label"
                :value="opt.value"
              />
            </el-select>
          </el-form-item>
        </el-col>
        <el-col :span="8">
          <el-form-item label="授权时长" :required="infoForm.durationUnit !== 'lifetime'">
            <el-input-number
              v-model="infoForm.durationValue"
              :min="infoForm.durationUnit === 'lifetime' ? 0 : 1"
              :disabled="infoForm.durationUnit === 'lifetime'"
              style="width: 100%"
            />
          </el-form-item>
        </el-col>
      </el-row>

      <el-row :gutter="16">
        <el-col :span="12">
          <el-form-item label="额外赠送积分">
            <el-switch v-model="infoForm.grantBonusPoints" />
          </el-form-item>
        </el-col>
        <el-col v-if="infoForm.grantBonusPoints" :span="12">
          <el-form-item label="赠送积分数">
            <el-input-number
              v-model="infoForm.bonusPoints"
              :min="0.01"
              :precision="2"
              :step="1"
              style="width: 100%"
            />
          </el-form-item>
        </el-col>
      </el-row>
    </template>
  </PlanCrudPageShell>
</template>

<style scoped>
.plan-meta {
  color: #667085;
  font-size: 12px;
}
</style>
