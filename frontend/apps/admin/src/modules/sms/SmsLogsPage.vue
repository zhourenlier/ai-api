<script setup lang="ts">
import ProductContextBanner from '../../shared/ProductContextBanner.vue';
import RequestErrorAlert from '../../shared/RequestErrorAlert.vue';
import { useSmsLogsPage } from './useSmsLogsPage';

const {
  productStore,
  loading,
  error,
  logs,
  total,
  page,
  pageSize,
  filter,
  settingVisible,
  settingLoading,
  settingSubmitting,
  settingDetail,
  settingForm,
  canReadSetting,
  canUpdateSetting,
  previewEffective,
  loadLogs,
  handleSearch,
  handleReset,
  handlePageChange,
  openSettingDialog,
  submitSetting,
  resolveSmsStatusView,
  formatSmsSceneLabel,
  formatSmsProviderLabel,
} = useSmsLogsPage();
</script>

<template>
  <section class="page-panel">
    <div class="toolbar">
      <h2>短信记录</h2>
      <div class="actions">
        <el-button
          v-if="canReadSetting"
          type="primary"
          plain
          :disabled="!productStore.currentProductKey"
          @click="openSettingDialog"
        >
          签名与模板设置
        </el-button>
        <el-button :loading="loading" :disabled="!productStore.currentProductKey" @click="loadLogs">
          刷新
        </el-button>
      </div>
    </div>

    <ProductContextBanner />
    <RequestErrorAlert :error="error" />

    <div class="filter-bar">
      <el-input
        v-model="filter.phone"
        placeholder="完整手机号精确筛选"
        clearable
        style="width: 190px"
        @keyup.enter="handleSearch"
      />
      <el-select v-model="filter.scene" placeholder="业务场景" clearable style="width: 130px">
        <el-option label="手机号登录" value="login" />
        <el-option label="绑定手机号" value="bind" />
      </el-select>
      <el-select v-model="filter.status" placeholder="发送状态" clearable style="width: 130px">
        <el-option label="发送成功" :value="1" />
        <el-option label="重试中" :value="2" />
        <el-option label="发送失败" :value="3" />
      </el-select>
      <el-select v-model="filter.provider" placeholder="短信通道" clearable style="width: 140px">
        <el-option label="阿里云短信" value="aliyun" />
        <el-option label="腾讯云短信" value="tencent" />
        <el-option label="日志桩 (log)" value="log" />
      </el-select>
      <el-input
        v-model="filter.messageId"
        placeholder="消息 ID (messageId)"
        clearable
        style="width: 210px"
        @keyup.enter="handleSearch"
      />
      <el-date-picker
        v-model="filter.dateRange"
        type="datetimerange"
        value-format="YYYY-MM-DDTHH:mm:ssZ"
        start-placeholder="开始时间"
        end-placeholder="结束时间"
        style="width: 340px"
      />
      <el-button type="primary" :loading="loading" @click="handleSearch">查询</el-button>
      <el-button @click="handleReset">重置</el-button>
    </div>

    <el-table v-loading="loading" :data="logs" border stripe>
      <el-table-column prop="id" label="ID" width="80" />
      <el-table-column prop="createdAt" label="发送时间" width="180" />
      <el-table-column prop="phone" label="手机号（脱敏）" width="140" />
      <el-table-column label="场景" width="110">
        <template #default="{ row }">
          {{ formatSmsSceneLabel(row.scene) }}
        </template>
      </el-table-column>
      <el-table-column label="通道" width="120">
        <template #default="{ row }">
          {{ formatSmsProviderLabel(row.provider) }}
        </template>
      </el-table-column>
      <el-table-column label="签名 / 模板" min-width="190">
        <template #default="{ row }">
          <div class="meta-cell">
            <span>{{ row.signName || '-' }}</span>
            <small class="muted">{{ row.templateId || '-' }}</small>
          </div>
        </template>
      </el-table-column>
      <el-table-column label="状态" width="105">
        <template #default="{ row }">
          <el-tag :type="resolveSmsStatusView(row.status).type" size="small">
            {{ resolveSmsStatusView(row.status).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="retryCount" label="重试" width="70" align="center" />
      <el-table-column label="耗时" width="90" align="right">
        <template #default="{ row }"> {{ row.durationMs }} ms </template>
      </el-table-column>
      <el-table-column label="网关回执 / 消息 ID" min-width="210">
        <template #default="{ row }">
          <div class="meta-cell">
            <span class="mono">{{ row.providerRequestId || row.messageId }}</span>
            <small v-if="row.providerSerialNo" class="muted mono">
              Serial: {{ row.providerSerialNo }}
            </small>
          </div>
        </template>
      </el-table-column>
      <el-table-column label="错误详情（脱敏）" min-width="220">
        <template #default="{ row }">
          <div v-if="row.errorCode || row.errorMessage" class="meta-cell">
            <span class="error-code">{{ row.errorCode || '-' }}</span>
            <el-tooltip
              v-if="row.errorMessage"
              :content="row.errorMessage"
              placement="top-start"
              :show-after="300"
            >
              <small class="error-text">{{ row.errorMessage }}</small>
            </el-tooltip>
          </div>
          <span v-else class="muted">-</span>
        </template>
      </el-table-column>
    </el-table>

    <div class="pager">
      <el-pagination
        v-model:current-page="page"
        :page-size="pageSize"
        :total="total"
        layout="total, prev, pager, next"
        @current-change="handlePageChange"
      />
    </div>

    <el-dialog v-model="settingVisible" title="产品短信签名与模板覆盖设置" width="660px">
      <div v-loading="settingLoading">
        <el-alert
          type="info"
          :closable="false"
          show-icon
          class="setting-tip"
          title="留空将自动清除产品覆盖并回退到全局默认配置；密钥凭证（AK/SK）仅由后端配置文件托管，不通过接口下发。"
        />

        <el-descriptions
          v-if="settingDetail"
          title="全局默认配置（只读）"
          :column="2"
          border
          size="small"
          class="global-box"
        >
          <el-descriptions-item label="当前激活通道">
            {{ formatSmsProviderLabel(settingDetail.global.provider) }}
          </el-descriptions-item>
          <el-descriptions-item label="全局默认签名">
            {{ settingDetail.global.signName || '未配置' }}
          </el-descriptions-item>
          <el-descriptions-item label="登录场景默认模板">
            {{ settingDetail.global.scenes.login.templateId || '未配置' }}
          </el-descriptions-item>
          <el-descriptions-item label="绑定场景默认模板">
            {{ settingDetail.global.scenes.bind.templateId || '未配置' }}
          </el-descriptions-item>
        </el-descriptions>

        <el-form label-width="140px" class="setting-form">
          <el-form-item label="产品默认签名">
            <el-input
              v-model="settingForm.signName"
              maxlength="64"
              clearable
              placeholder="留空回退全局默认签名"
            />
          </el-form-item>
          <el-form-item label="登录场景独立签名">
            <el-input
              v-model="settingForm.loginSignName"
              maxlength="64"
              clearable
              placeholder="可选：留空回退产品默认或全局登录签名"
            />
          </el-form-item>
          <el-form-item label="登录场景模板编码">
            <el-input
              v-model="settingForm.loginTemplateId"
              maxlength="64"
              clearable
              placeholder="如 SMS_123456789（留空回退全局登录模板）"
            />
          </el-form-item>
          <el-form-item label="绑定场景独立签名">
            <el-input
              v-model="settingForm.bindSignName"
              maxlength="64"
              clearable
              placeholder="可选：留空回退产品默认或全局绑定签名"
            />
          </el-form-item>
          <el-form-item label="绑定场景模板编码">
            <el-input
              v-model="settingForm.bindTemplateId"
              maxlength="64"
              clearable
              placeholder="如 SMS_987654321（留空回退全局绑定模板）"
            />
          </el-form-item>
        </el-form>

        <div class="effective-preview">
          <strong>当前实时生效预览：</strong>
          <span>
            登录：{{ previewEffective.loginSign || '未配置签名' }} /
            {{ previewEffective.loginTemplateId || '未配置模板' }}
          </span>
          <span>
            绑定：{{ previewEffective.bindSign || '未配置签名' }} /
            {{ previewEffective.bindTemplateId || '未配置模板' }}
          </span>
        </div>
      </div>

      <template #footer>
        <el-button @click="settingVisible = false">关闭</el-button>
        <el-button
          v-if="canUpdateSetting"
          type="primary"
          :loading="settingSubmitting"
          @click="submitSetting"
        >
          保存覆盖配置
        </el-button>
      </template>
    </el-dialog>
  </section>
</template>

<style scoped>
.toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 12px;
}

.actions {
  display: flex;
  gap: 8px;
}

.filter-bar {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  margin: 12px 0 16px;
}

.meta-cell {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.muted {
  color: #6b7280;
  font-size: 12px;
}

.mono {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 12px;
  word-break: break-all;
}

.error-code {
  color: #b91c1c;
  font-weight: 500;
  font-size: 12px;
}

.error-text {
  color: #6b7280;
  font-size: 12px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 240px;
}

.pager {
  display: flex;
  justify-content: flex-end;
  margin-top: 16px;
}

.setting-tip,
.global-box {
  margin-bottom: 16px;
}

.setting-form {
  margin-top: 8px;
}

.effective-preview {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 10px 12px;
  background: #f8fafc;
  border: 1px solid #e2e8f0;
  border-radius: 6px;
  font-size: 13px;
  color: #334155;
}
</style>
