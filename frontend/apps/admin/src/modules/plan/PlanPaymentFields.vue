<script setup lang="ts">
import { onMounted, ref } from 'vue';
import type { AdminPaymentAccountOption } from '@project/api-client';
import { useAdminApi } from '../../app/services';
import type { PlanBaseFormState } from './plan-form';

const form = defineModel<PlanBaseFormState>({ required: true });
const paramsPlaceholder = '请输入合法 JSON 对象，例如 {"theme": "gold"}';
const api = useAdminApi();
const alipayAccounts = ref<AdminPaymentAccountOption[]>([]);

onMounted(async () => {
  try {
    const res = await api.listPaymentAccountOptions(3);
    alipayAccounts.value = res.items ?? [];
  } catch {
    alipayAccounts.value = [];
  }
});
</script>

<template>
  <el-divider content-position="left">支付公共扩展字段（支持二级索引检索）</el-divider>

  <el-row :gutter="16">
    <el-col :span="12">
      <el-form-item label="微信商户号">
        <el-input
          v-model="form.wechatMchId"
          placeholder="留空走产品默认商户"
          maxlength="64"
          clearable
        />
      </el-form-item>
    </el-col>
    <el-col :span="12">
      <el-form-item label="支付宝收单账号">
        <el-select
          v-model="form.alipayMchId"
          placeholder="留空走产品默认支付宝账号"
          filterable
          allow-create
          clearable
          style="width: 100%"
        >
          <el-option
            v-for="opt in alipayAccounts"
            :key="opt.code"
            :label="`${opt.name} (${opt.code})${opt.isSandbox ? ' [沙箱]' : ''}`"
            :value="opt.code"
          />
        </el-select>
      </el-form-item>
    </el-col>
  </el-row>

  <el-row :gutter="16">
    <el-col :span="12">
      <el-form-item label="iOS 商品 ID">
        <el-input
          v-model="form.iosProductId"
          placeholder="Apple IAP Product ID（同产品唯一）"
          maxlength="128"
          clearable
        />
      </el-form-item>
    </el-col>
    <el-col :span="12">
      <el-form-item label="安卓商品 ID">
        <el-input
          v-model="form.androidProductId"
          placeholder="预留 Google Play / 安卓渠道 ID"
          maxlength="128"
          clearable
        />
      </el-form-item>
    </el-col>
  </el-row>

  <el-form-item label="连续订阅商品">
    <el-switch v-model="form.autoRenew" active-text="是（连续包周期）" inactive-text="否" />
  </el-form-item>

  <el-divider content-position="left">其他扩展参数（params JSON）</el-divider>

  <el-form-item label="params">
    <el-input
      v-model="form.paramsJson"
      type="textarea"
      :rows="3"
      :placeholder="paramsPlaceholder"
    />
  </el-form-item>
</template>
