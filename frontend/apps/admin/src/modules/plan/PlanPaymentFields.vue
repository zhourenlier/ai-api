<script setup lang="ts">
import { onMounted, ref } from 'vue';
import type { AdminPaymentAccountOption } from '@project/api-client';
import { useAdminApi } from '../../app/services';
import type { PlanBaseFormState } from './plan-form';

const form = defineModel<PlanBaseFormState>({ required: true });
const paramsPlaceholder = '请输入合法 JSON 对象，例如 {"theme": "gold"}';
const api = useAdminApi();
const alipayAccounts = ref<AdminPaymentAccountOption[]>([]);
const wechatAccounts = ref<AdminPaymentAccountOption[]>([]);

onMounted(async () => {
  try {
    const [aliRes, wxRes] = await Promise.all([
      api.listPaymentAccountOptions(3),
      api.listPaymentAccountOptions(2),
    ]);
    alipayAccounts.value = aliRes.items ?? [];
    wechatAccounts.value = wxRes.items ?? [];
  } catch {
    alipayAccounts.value = [];
    wechatAccounts.value = [];
  }
});
</script>

<template>
  <el-divider content-position="left">支付公共扩展字段（支持二级索引检索）</el-divider>

  <el-row :gutter="16">
    <el-col :span="12">
      <el-form-item label="微信收单账号">
        <el-select
          v-model="form.wechatMchId"
          placeholder="留空走产品默认微信账号"
          filterable
          allow-create
          clearable
          style="width: 100%"
        >
          <el-option
            v-for="opt in wechatAccounts"
            :key="opt.code"
            :label="`${opt.name} (${opt.code})`"
            :value="opt.code"
          />
        </el-select>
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
