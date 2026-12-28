<script setup lang="ts">
import { PLAN_STATUS_OPTIONS } from '../../shared/status';
import type { PlanBaseFormState } from './plan-form';

const form = defineModel<PlanBaseFormState>({ required: true });
</script>

<template>
  <el-row :gutter="16">
    <el-col :span="12">
      <el-form-item label="套餐编码" required>
        <el-input
          v-model="form.code"
          placeholder="如 vip_month_01（2~64 位字母数字_-）"
          maxlength="64"
        />
      </el-form-item>
    </el-col>
    <el-col :span="12">
      <el-form-item label="套餐名称" required>
        <el-input v-model="form.name" placeholder="请输入套餐展示名称" maxlength="100" />
      </el-form-item>
    </el-col>
  </el-row>

  <el-row :gutter="16">
    <el-col :span="12">
      <el-form-item label="副标题">
        <el-input
          v-model="form.subtitle"
          placeholder="卖点简述，如：折合 ¥0.6/天"
          maxlength="255"
        />
      </el-form-item>
    </el-col>
    <el-col :span="12">
      <el-form-item label="推荐角标">
        <el-input v-model="form.badge" placeholder="如：推荐、限时特惠" maxlength="32" />
      </el-form-item>
    </el-col>
  </el-row>

  <el-row :gutter="16">
    <el-col :span="8">
      <el-form-item label="售价（元）" required>
        <el-input-number
          v-model="form.priceYuan"
          :min="0"
          :precision="2"
          :step="1"
          style="width: 100%"
        />
      </el-form-item>
    </el-col>
    <el-col :span="8">
      <el-form-item label="划线价（元）">
        <el-input-number
          v-model="form.originalPriceYuan"
          :min="0"
          :precision="2"
          :step="1"
          style="width: 100%"
        />
      </el-form-item>
    </el-col>
    <el-col :span="8">
      <el-form-item label="币种">
        <el-input v-model="form.currency" placeholder="默认 CNY" maxlength="8" />
      </el-form-item>
    </el-col>
  </el-row>

  <el-row :gutter="16">
    <el-col :span="8">
      <el-form-item label="状态">
        <el-radio-group v-model="form.status">
          <el-radio v-for="opt in PLAN_STATUS_OPTIONS" :key="opt.value" :value="opt.value">
            {{ opt.label }}
          </el-radio>
        </el-radio-group>
      </el-form-item>
    </el-col>
    <el-col :span="8">
      <el-form-item label="允许子系统改价">
        <el-switch v-model="form.allowCustomPrice" />
      </el-form-item>
    </el-col>
    <el-col :span="8">
      <el-form-item label="排序权重">
        <el-input-number v-model="form.sortOrder" :min="0" :max="99999" style="width: 100%" />
      </el-form-item>
    </el-col>
  </el-row>

  <el-form-item label="内部备注">
    <el-input
      v-model="form.remark"
      type="textarea"
      :rows="2"
      maxlength="500"
      placeholder="仅后台内部可见，不下发客户端"
    />
  </el-form-item>
</template>
