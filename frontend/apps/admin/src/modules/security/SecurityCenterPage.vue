<script setup lang="ts">
import { onMounted } from 'vue';
import RequestErrorAlert from '../../shared/RequestErrorAlert.vue';
import { formatDateTime } from '../../shared/format';
import { useSecurityCenterPage } from './useSecurityCenterPage';

const {
  status,
  loading,
  error,
  setupInfo,
  qrDataUrl,
  settingUp,
  enableCode,
  enabling,
  totpError,
  disableDialogVisible,
  disablePassword,
  disableCode,
  disabling,
  disableError,
  passwordForm,
  changingPassword,
  passwordError,
  load,
  startTotpSetup,
  cancelTotpSetup,
  copySecret,
  confirmEnableTotp,
  openDisableDialog,
  confirmDisableTotp,
  submitChangePassword,
} = useSecurityCenterPage();

onMounted(load);
</script>

<template>
  <section class="page">
    <div class="page-heading">
      <div>
        <p class="eyebrow">系统管理</p>
        <h1>账号安全</h1>
      </div>
    </div>

    <RequestErrorAlert v-if="error" :error="error" />
    <el-skeleton v-if="loading && !status" :rows="6" animated />

    <div v-else-if="status" class="security-grid">
      <el-card shadow="never">
        <template #header>
          <div class="card-header">
            <span>安全概览</span>
            <el-tag :type="status.ipWhitelistEnabled ? 'success' : 'info'">
              全局 IP 白名单：{{ status.ipWhitelistEnabled ? '已启用' : '未启用' }}
            </el-tag>
          </div>
        </template>
        <el-descriptions :column="2" border>
          <el-descriptions-item label="谷歌验证器（2FA）">
            <el-tag :type="status.totpEnabled ? 'success' : 'warning'">
              {{ status.totpEnabled ? '已启用' : '未启用' }}
            </el-tag>
          </el-descriptions-item>
          <el-descriptions-item label="密码状态">
            <el-tag :type="status.passwordExpired ? 'danger' : 'success'">
              {{ status.passwordExpired ? '建议更换密码' : '正常' }}
            </el-tag>
          </el-descriptions-item>
          <el-descriptions-item label="上次修改密码">
            {{ status.passwordChangedAt ? formatDateTime(status.passwordChangedAt) : '尚未记录' }}
          </el-descriptions-item>
          <el-descriptions-item label="已使用天数 / 建议周期">
            {{ status.passwordAgeDays }} 天 / {{ status.passwordMaxAgeDays }} 天
          </el-descriptions-item>
        </el-descriptions>
      </el-card>

      <el-card shadow="never">
        <template #header>
          <div class="card-header">
            <span>谷歌验证器（TOTP 2FA）</span>
            <el-button
              v-if="status.totpEnabled"
              type="danger"
              plain
              size="small"
              @click="openDisableDialog"
            >
              关闭 2FA
            </el-button>
            <el-button
              v-else-if="!setupInfo"
              type="primary"
              size="small"
              :loading="settingUp"
              @click="startTotpSetup"
            >
              绑定谷歌验证器
            </el-button>
          </div>
        </template>

        <p class="card-desc">
          启用后，登录管理后台时除输入用户名与密码外，还需输入手机谷歌验证器（Google Authenticator /
          Microsoft Authenticator / 1Password）生成的 6 位动态码。如手机丢失，请联系超级管理员在
          “管理员”列表中为您重置 2FA。
        </p>

        <RequestErrorAlert v-if="totpError" :error="totpError" />

        <div v-if="setupInfo" class="totp-setup">
          <div class="qr-box">
            <el-image
              v-if="qrDataUrl"
              :src="qrDataUrl"
              alt="TOTP 二维码"
              class="qr-image"
              fit="contain"
            />
            <p class="qr-hint">请使用谷歌验证器扫码</p>
          </div>
          <div class="setup-steps">
            <p class="step-label">1. 若无法扫码，请手动输入以下 Base32 密钥：</p>
            <div class="secret-row">
              <code class="secret-code">{{ setupInfo.secret }}</code>
              <el-button size="small" @click="copySecret">复制密钥</el-button>
            </div>
            <p class="step-label">2. 输入验证器显示的 6 位动态码完成绑定：</p>
            <div class="verify-row">
              <el-input
                v-model="enableCode"
                maxlength="6"
                inputmode="numeric"
                placeholder="6 位数字动态码"
                style="width: 180px"
                @keyup.enter="confirmEnableTotp"
              />
              <el-button type="primary" :loading="enabling" @click="confirmEnableTotp">
                确认启用
              </el-button>
              <el-button @click="cancelTotpSetup">取消</el-button>
            </div>
          </div>
        </div>
      </el-card>

      <el-card shadow="never">
        <template #header>
          <div class="card-header">
            <span>修改登录密码</span>
          </div>
        </template>
        <p class="card-desc">
          新密码长度不少于 12 位，且需包含大写字母、小写字母、数字、特殊字符中的至少 3 类。
        </p>
        <RequestErrorAlert v-if="passwordError" :error="passwordError" />
        <el-form label-position="top" class="password-form" @submit.prevent="submitChangePassword">
          <el-form-item label="当前密码">
            <el-input
              v-model="passwordForm.oldPassword"
              type="password"
              show-password
              autocomplete="current-password"
              :disabled="changingPassword"
            />
          </el-form-item>
          <el-form-item label="新密码">
            <el-input
              v-model="passwordForm.newPassword"
              type="password"
              show-password
              autocomplete="new-password"
              :disabled="changingPassword"
            />
          </el-form-item>
          <el-form-item label="确认新密码">
            <el-input
              v-model="passwordForm.confirmPassword"
              type="password"
              show-password
              autocomplete="new-password"
              :disabled="changingPassword"
            />
          </el-form-item>
          <el-button type="primary" native-type="submit" :loading="changingPassword">
            保存新密码
          </el-button>
        </el-form>
      </el-card>
    </div>

    <el-dialog
      v-model="disableDialogVisible"
      :close-on-click-modal="false"
      title="关闭谷歌验证器（2FA）"
      width="440px"
    >
      <el-form label-position="top">
        <el-form-item label="当前登录密码">
          <el-input
            v-model="disablePassword"
            type="password"
            show-password
            autocomplete="current-password"
            :disabled="disabling"
          />
        </el-form-item>
        <el-form-item label="6 位谷歌验证器动态码">
          <el-input
            v-model="disableCode"
            maxlength="6"
            inputmode="numeric"
            placeholder="请输入 6 位数字动态码"
            :disabled="disabling"
          />
        </el-form-item>
        <RequestErrorAlert v-if="disableError" :error="disableError" />
      </el-form>
      <template #footer>
        <el-button :disabled="disabling" @click="disableDialogVisible = false">取消</el-button>
        <el-button type="danger" :loading="disabling" @click="confirmDisableTotp">
          确认关闭
        </el-button>
      </template>
    </el-dialog>
  </section>
</template>

<style scoped>
.page-heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 20px;
}

.eyebrow {
  margin: 0 0 6px;
  color: #667085;
  font-size: 13px;
}

h1 {
  margin: 0;
  color: #172033;
  font-size: 24px;
}

.security-grid {
  display: grid;
  gap: 16px;
}

.card-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-weight: 600;
}

.card-desc {
  margin: 0 0 16px;
  color: #667085;
  font-size: 13px;
  line-height: 1.6;
}

.totp-setup {
  display: flex;
  flex-wrap: wrap;
  gap: 24px;
  align-items: flex-start;
  padding: 16px;
  border: 1px solid #e7ecf3;
  border-radius: 6px;
  background: #f9fbfe;
}

.qr-box {
  text-align: center;
}

.qr-image {
  display: block;
  width: 200px;
  height: 200px;
  border: 1px solid #dce5f2;
  border-radius: 6px;
  background: #ffffff;
}

.qr-hint {
  margin: 8px 0 0;
  color: #667085;
  font-size: 12px;
}

.setup-steps {
  flex: 1;
  min-width: 260px;
}

.step-label {
  margin: 0 0 8px;
  color: #344054;
  font-size: 13px;
  font-weight: 500;
}

.secret-row,
.verify-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
  margin-bottom: 16px;
}

.secret-code {
  padding: 6px 10px;
  border: 1px solid #dce5f2;
  border-radius: 4px;
  background: #ffffff;
  color: #172033;
  font-size: 13px;
  letter-spacing: 0.06em;
}

.password-form {
  max-width: 420px;
}
</style>
