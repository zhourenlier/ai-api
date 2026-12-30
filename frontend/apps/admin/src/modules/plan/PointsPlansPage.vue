<script setup lang="ts">
import PlanCrudPageShell from './PlanCrudPageShell.vue';
import { usePointsPlansPage } from './usePointsPlansPage';

const crud = usePointsPlansPage();
</script>

<template>
  <PlanCrudPageShell
    title="积分套餐"
    entity-label="积分套餐"
    benefit-column-label="积分权益"
    plan-info-section-title="积分套餐权益信息（planInfo）"
    permission-prefix="product.plan.points"
    :crud="crud"
  >
    <template #benefit-column="{ row }">
      <div>
        基础 {{ row.planInfo.points }} 积分
        <span v-if="row.planInfo.bonusPoints > 0"> + 赠 {{ row.planInfo.bonusPoints }} 积分 </span>
      </div>
      <div class="plan-meta">
        {{
          row.planInfo.expireDays > 0 ? `基础 ${row.planInfo.expireDays} 天有效` : '基础永久有效'
        }}
        <span
          v-if="
            row.planInfo.bonusPoints > 0 &&
            row.planInfo.bonusExpireDays !== undefined &&
            row.planInfo.bonusExpireDays !== null
          "
        >
          ·
          {{
            row.planInfo.bonusExpireDays > 0
              ? `赠分 ${row.planInfo.bonusExpireDays} 天有效`
              : '赠分永久有效'
          }}
        </span>
      </div>
    </template>

    <template #plan-info-fields="{ infoForm }">
      <el-row :gutter="16">
        <el-col :span="8">
          <el-form-item label="基础积分数" required>
            <el-input-number
              v-model="infoForm.points"
              :min="0.01"
              :precision="2"
              :step="1"
              style="width: 100%"
            />
          </el-form-item>
        </el-col>
        <el-col :span="8">
          <el-form-item label="额外赠送积分">
            <el-input-number
              v-model="infoForm.bonusPoints"
              :min="0"
              :precision="2"
              :step="1"
              style="width: 100%"
            />
          </el-form-item>
        </el-col>
        <el-col :span="8">
          <el-form-item label="基础有效天数">
            <el-input-number
              v-model="infoForm.expireDays"
              :min="0"
              placeholder="0 表示永久有效"
              style="width: 100%"
            />
          </el-form-item>
        </el-col>
      </el-row>

      <el-row v-if="infoForm.bonusPoints > 0" :gutter="16">
        <el-col :span="12">
          <el-form-item label="赠分独立有效期">
            <el-switch v-model="infoForm.separateBonusExpire" />
          </el-form-item>
        </el-col>
        <el-col v-if="infoForm.separateBonusExpire" :span="12">
          <el-form-item label="赠分有效天数">
            <el-input-number
              v-model="infoForm.bonusExpireDays"
              :min="0"
              placeholder="0 永久 / >0 临时"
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
