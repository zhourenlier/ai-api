<script setup lang="ts">
import { onMounted, watch } from 'vue';
import { useAdminProductStore } from '../product/product-store';
import { usePaymentAccountsPage } from './usePaymentAccountsPage';

const productStore = useAdminProductStore();

const {
  activeTab,
  loading,
  saving,
  items,
  total,
  page,
  pageSize,
  keyword,
  providerFilter,
  dialogVisible,
  editingId,
  form,
  channelLoading,
  channelSaving,
  alipayOptions,
  wechatOptions,
  channelView,
  channelForm,
  loadAccounts,
  openCreate,
  openEdit,
  submitAccount,
  removeAccount,
  loadProductChannels,
  saveProductChannels,
} = usePaymentAccountsPage();

watch(
  () => [activeTab.value, productStore.currentProductKey] as const,
  ([tab, productKey]) => {
    if (tab === 'channels') {
      if (productKey) {
        void loadProductChannels();
      } else {
        channelView.value = null;
      }
    } else {
      void loadAccounts();
    }
  },
);

onMounted(() => {
  void loadAccounts();
});
</script>

<template>
  <section class="page-panel">
    <el-tabs v-model="activeTab">
      <el-tab-pane label="全局支付账号池" name="accounts">
        <div class="toolbar">
          <el-input
            v-model="keyword"
            placeholder="搜索编码 / 名称 / AppID / 商户号"
            clearable
            style="width: 260px"
            @keyup.enter="loadAccounts"
          />
          <el-select v-model="providerFilter" placeholder="全部渠道" clearable style="width: 140px">
            <el-option label="支付宝" :value="3" />
            <el-option label="微信支付" :value="2" />
          </el-select>
          <el-button type="primary" @click="loadAccounts">查询</el-button>
          <el-button type="success" @click="openCreate">新增支付账号</el-button>
        </div>

        <el-table v-loading="loading" :data="items" border stripe>
          <el-table-column prop="code" label="账号编码" width="140" />
          <el-table-column prop="name" label="账号名称" min-width="150" />
          <el-table-column label="渠道" width="100">
            <template #default="{ row }">
              <el-tag :type="row.provider === 3 ? 'primary' : 'success'">
                {{ row.provider === 3 ? '支付宝' : '微信支付' }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column prop="appId" label="AppID" min-width="150" />
          <el-table-column label="验签/环境" width="160">
            <template #default="{ row }">
              <span>{{ row.signMode === 2 ? '公钥证书' : '普通公钥' }}</span>
              <el-tag v-if="row.isSandbox" type="warning" size="small" style="margin-left: 6px">
                沙箱
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column label="状态" width="90">
            <template #default="{ row }">
              <el-tag :type="row.status === 1 ? 'success' : 'info'">
                {{ row.status === 1 ? '启用' : '停用' }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column prop="renderedNotifyUrl" label="Webhook 回调地址" min-width="240" />
          <el-table-column label="操作" width="150" fixed="right">
            <template #default="{ row }">
              <el-button link type="primary" @click="openEdit(row)">编辑</el-button>
              <el-button link type="danger" @click="removeAccount(row)">删除</el-button>
            </template>
          </el-table-column>
        </el-table>

        <div class="pager">
          <el-pagination
            v-model:current-page="page"
            v-model:page-size="pageSize"
            layout="total, prev, pager, next"
            :total="total"
            @current-change="loadAccounts"
          />
        </div>
      </el-tab-pane>

      <el-tab-pane label="当前产品支付渠道" name="channels">
        <el-form v-loading="channelLoading" label-width="160px" style="max-width: 720px">
          <el-form-item label="公共收银台 URL 模板">
            <el-input v-model="channelForm.checkout_url_template" />
            <div v-if="channelView?.renderedCheckoutUrl" class="hint">
              预览：{{ channelView.renderedCheckoutUrl }}
            </div>
          </el-form-item>
          <el-divider content-position="left">支付宝渠道设置</el-divider>
          <el-form-item label="启用支付宝支付">
            <el-switch v-model="channelForm.alipayEnabled" />
          </el-form-item>
          <el-form-item label="默认支付宝收单账号">
            <el-select
              v-model="channelForm.alipayDefaultCode"
              placeholder="选择启用中的支付宝账号"
              clearable
              style="width: 100%"
            >
              <el-option
                v-for="opt in alipayOptions"
                :key="opt.code"
                :label="`${opt.name} (${opt.code} / ${opt.appId})${opt.isSandbox ? ' [沙箱]' : ''}`"
                :value="opt.code"
              />
            </el-select>
          </el-form-item>
          <el-form-item label="支付宝回调地址模板">
            <el-input v-model="channelForm.alipayNotifyTemplate" />
            <div v-if="channelView?.renderedAlipayNotifyUrl" class="hint">
              渲染地址：{{ channelView.renderedAlipayNotifyUrl }}
            </div>
          </el-form-item>
          <el-divider content-position="left">微信支付渠道设置</el-divider>
          <el-form-item label="启用微信支付">
            <el-switch v-model="channelForm.wechatEnabled" />
          </el-form-item>
          <el-form-item label="默认微信收单账号">
            <el-select
              v-model="channelForm.wechatDefaultCode"
              placeholder="选择启用中的微信支付账号"
              clearable
              style="width: 100%"
            >
              <el-option
                v-for="opt in wechatOptions"
                :key="opt.code"
                :label="`${opt.name} (${opt.code} / ${opt.mchId || opt.appId})`"
                :value="opt.code"
              />
            </el-select>
          </el-form-item>
          <el-form-item label="微信回调地址模板">
            <el-input v-model="channelForm.wechatNotifyTemplate" />
            <div v-if="channelView?.renderedWechatNotifyUrl" class="hint">
              渲染地址：{{ channelView.renderedWechatNotifyUrl }}
            </div>
          </el-form-item>
          <el-form-item>
            <el-button type="primary" :loading="channelSaving" @click="saveProductChannels">
              保存产品支付渠道设置
            </el-button>
          </el-form-item>
        </el-form>
      </el-tab-pane>
    </el-tabs>

    <el-dialog
      v-model="dialogVisible"
      :title="editingId ? '编辑支付账号（密钥留空则保持原密文）' : '新增全局支付账号'"
      width="680px"
    >
      <el-form label-width="130px">
        <el-form-item label="渠道类型">
          <el-select v-model="form.provider" :disabled="Boolean(editingId)">
            <el-option label="支付宝" :value="3" />
            <el-option label="微信支付" :value="2" />
          </el-select>
        </el-form-item>
        <el-form-item label="唯一编码 (code)">
          <el-input v-model="form.code" :disabled="Boolean(editingId)" placeholder="如 ali_main" />
        </el-form-item>
        <el-form-item label="展示名称">
          <el-input v-model="form.name" placeholder="如 主公司支付宝企业号" />
        </el-form-item>
        <el-form-item label="AppID">
          <el-input v-model="form.appId" placeholder="支付宝 AppID / 微信主 AppID" />
        </el-form-item>
        <el-form-item label="商户号 (mchId)">
          <el-input v-model="form.mchId" placeholder="微信必填商户号，支付宝选填 PID" />
        </el-form-item>
        <el-form-item label="签名模式">
          <el-radio-group v-model="form.signMode">
            <el-radio :value="1">
              {{ form.provider === 2 ? '微信支付公钥模式（新商户推荐）' : '普通公钥模式' }}
            </el-radio>
            <el-radio :value="2">
              {{ form.provider === 2 ? '平台证书模式（老商户兼容）' : '公钥证书模式' }}
            </el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="沙箱网关 / 状态">
          <el-switch v-model="form.isSandbox" active-text="沙箱" inactive-text="正式" />
          <el-switch
            v-model="form.status"
            :active-value="1"
            :inactive-value="0"
            active-text="启用"
            inactive-text="停用"
            style="margin-left: 24px"
          />
        </el-form-item>
        <el-form-item :label="form.provider === 2 ? '商户私钥 (apiclient_key)' : '应用私钥'">
          <el-input
            v-model="form.privateKey"
            type="textarea"
            :rows="3"
            placeholder="编辑时留空则保留已加密存储的私钥"
          />
        </el-form-item>
        <template v-if="form.provider === 3">
          <el-form-item v-if="form.signMode === 1" label="支付宝公钥">
            <el-input v-model="form.alipayPublicKey" type="textarea" :rows="3" />
          </el-form-item>
          <template v-else>
            <el-form-item label="应用公钥证书">
              <el-input v-model="form.appCert" type="textarea" :rows="2" />
            </el-form-item>
            <el-form-item label="支付宝公钥证书">
              <el-input v-model="form.alipayPublicCert" type="textarea" :rows="2" />
            </el-form-item>
            <el-form-item label="支付宝根证书">
              <el-input v-model="form.alipayRootCert" type="textarea" :rows="2" />
            </el-form-item>
          </template>
        </template>
        <template v-else>
          <el-form-item label="APIv3 密钥 (32位)">
            <el-input
              v-model="form.wechatApiV3Key"
              show-password
              placeholder="编辑时留空则保留原密文"
            />
          </el-form-item>
          <el-form-item label="商户证书序列号">
            <el-input v-model="form.wechatSerialNo" placeholder="微信商户平台 API 证书序列号" />
          </el-form-item>
          <template v-if="form.signMode === 1">
            <el-form-item label="微信支付公钥 ID">
              <el-input v-model="form.wechatPublicKeyId" placeholder="PUB_KEY_ID_..." />
            </el-form-item>
            <el-form-item label="微信支付公钥 PEM">
              <el-input
                v-model="form.wechatPublicKey"
                type="textarea"
                :rows="3"
                placeholder="编辑时留空则保留原密文"
              />
            </el-form-item>
          </template>
          <el-form-item v-else label="平台证书 PEM (选填)">
            <el-input
              v-model="form.wechatPlatformCert"
              type="textarea"
              :rows="3"
              placeholder="留空时运行时自动调用 /v3/certificates 拉取并缓存"
            />
          </el-form-item>
          <el-form-item label="服务号 / 小程序 AppID">
            <el-row :gutter="8" style="width: 100%">
              <el-col :span="12">
                <el-input v-model="form.wechatAppIds!.mp" placeholder="服务号 MP AppID (JSAPI)" />
              </el-col>
              <el-col :span="12">
                <el-input v-model="form.wechatAppIds!.miniapp" placeholder="微信小程序 AppID" />
              </el-col>
            </el-row>
          </el-form-item>
          <el-form-item label="App / Web AppID">
            <el-row :gutter="8" style="width: 100%">
              <el-col :span="12">
                <el-input v-model="form.wechatAppIds!.app" placeholder="移动应用 AppID" />
              </el-col>
              <el-col :span="12">
                <el-input v-model="form.wechatAppIds!.web" placeholder="开放平台网站 AppID" />
              </el-col>
            </el-row>
          </el-form-item>
          <el-form-item label="公众号/小程序 Secret">
            <el-row :gutter="8" style="width: 100%">
              <el-col :span="12">
                <el-input
                  v-model="form.wechatMpSecret"
                  show-password
                  placeholder="留空自动复用第三方登录池密钥"
                />
              </el-col>
              <el-col :span="12">
                <el-input
                  v-model="form.wechatMiniAppSecret"
                  show-password
                  placeholder="小程序 Secret（选填）"
                />
              </el-col>
            </el-row>
          </el-form-item>
        </template>
        <el-form-item label="回调覆盖 URL">
          <el-input
            v-model="form.notifyUrlOverride"
            placeholder="留空默认使用 {common_url}/webhooks/{provider}/notify/{account_code}"
          />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="form.remark" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="submitAccount">保存</el-button>
      </template>
    </el-dialog>
  </section>
</template>

<style scoped>
.toolbar {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  margin-bottom: 16px;
}
.pager {
  margin-top: 16px;
  display: flex;
  justify-content: flex-end;
}
.hint {
  font-size: 12px;
  color: #64748b;
  margin-top: 4px;
  word-break: break-all;
}
</style>
