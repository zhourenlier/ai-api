/**
 * 模块说明：账号安全中心组合式状态与交互逻辑，涵盖 2FA 绑定/关闭与自助修改密码。
 */
import { ref } from 'vue';
import { ElMessage } from 'element-plus';
import QRCode from 'qrcode';
import type { AdminClient, AdminSecurityStatus, TotpSetup } from '@project/api-client';
import { useAdminApi } from '../../app/services';
import { useAdminSessionStore, type AdminSessionStore } from '../auth/session';

/** 检查新密码是否满足至少 12 位且包含大/小写字母、数字、特殊字符中至少 3 类。 */
export function validateAdminPasswordStrength(password: string): string {
  if (password.length < 12) return '新密码长度不能少于 12 位。';
  let classes = 0;
  if (/[a-z]/.test(password)) classes += 1;
  if (/[A-Z]/.test(password)) classes += 1;
  if (/[0-9]/.test(password)) classes += 1;
  if (/[^a-zA-Z0-9]/.test(password)) classes += 1;
  if (classes < 3) return '新密码需包含大写字母、小写字母、数字、特殊字符中的至少 3 类。';
  return '';
}

/** 组装账号安全中心页面状态、TOTP 2FA 二维码绑定流程与自助改密操作。 */
export function useSecurityCenterPage(
  api: AdminClient = useAdminApi(),
  session: AdminSessionStore = useAdminSessionStore(),
) {
  const status = ref<AdminSecurityStatus | null>(null);
  const loading = ref(false);
  const error = ref<unknown>(null);

  const setupInfo = ref<TotpSetup | null>(null);
  const qrDataUrl = ref('');
  const settingUp = ref(false);
  const enableCode = ref('');
  const enabling = ref(false);
  const totpError = ref<unknown>(null);

  const disableDialogVisible = ref(false);
  const disablePassword = ref('');
  const disableCode = ref('');
  const disabling = ref(false);
  const disableError = ref<unknown>(null);

  const passwordForm = ref({ oldPassword: '', newPassword: '', confirmPassword: '' });
  const changingPassword = ref(false);
  const passwordError = ref<unknown>(null);

  async function load() {
    loading.value = true;
    error.value = null;
    try {
      status.value = await api.getMySecurity();
    } catch (cause) {
      error.value = cause;
    } finally {
      loading.value = false;
    }
  }

  async function startTotpSetup() {
    settingUp.value = true;
    totpError.value = null;
    try {
      const setup = await api.setupMyTotp();
      setupInfo.value = setup;
      enableCode.value = '';
      qrDataUrl.value = await QRCode.toDataURL(setup.otpauthUri, { width: 200, margin: 1 });
    } catch (cause) {
      totpError.value = cause;
    } finally {
      settingUp.value = false;
    }
  }

  function cancelTotpSetup() {
    setupInfo.value = null;
    qrDataUrl.value = '';
    enableCode.value = '';
    totpError.value = null;
  }

  async function copySecret() {
    if (!setupInfo.value?.secret) return;
    try {
      await navigator.clipboard.writeText(setupInfo.value.secret);
      ElMessage.success('已复制 Base32 密钥');
    } catch {
      ElMessage.warning('浏览器不支持自动复制，请手动选择复制密钥');
    }
  }

  async function confirmEnableTotp() {
    const code = enableCode.value.trim();
    if (!/^\d{6}$/.test(code)) {
      totpError.value = new Error('请输入 6 位数字谷歌验证器动态码。');
      return;
    }
    enabling.value = true;
    totpError.value = null;
    try {
      status.value = await api.enableMyTotp({ totpCode: code });
      cancelTotpSetup();
      await session.refreshPrincipal().catch(() => {});
      ElMessage.success('已启用谷歌验证器二次验证');
    } catch (cause) {
      totpError.value = cause;
    } finally {
      enabling.value = false;
    }
  }

  function openDisableDialog() {
    disablePassword.value = '';
    disableCode.value = '';
    disableError.value = null;
    disableDialogVisible.value = true;
  }

  async function confirmDisableTotp() {
    const code = disableCode.value.trim();
    if (!disablePassword.value) {
      disableError.value = new Error('请输入当前登录密码。');
      return;
    }
    if (!/^\d{6}$/.test(code)) {
      disableError.value = new Error('请输入 6 位数字谷歌验证器动态码。');
      return;
    }
    disabling.value = true;
    disableError.value = null;
    try {
      status.value = await api.disableMyTotp({
        password: disablePassword.value,
        totpCode: code,
      });
      disableDialogVisible.value = false;
      await session.refreshPrincipal().catch(() => {});
      ElMessage.success('已关闭谷歌验证器二次验证');
    } catch (cause) {
      disableError.value = cause;
    } finally {
      disabling.value = false;
    }
  }

  async function submitChangePassword() {
    passwordError.value = null;
    const { oldPassword, newPassword, confirmPassword } = passwordForm.value;
    if (!oldPassword) {
      passwordError.value = new Error('请输入当前密码。');
      return;
    }
    const strengthErr = validateAdminPasswordStrength(newPassword);
    if (strengthErr) {
      passwordError.value = new Error(strengthErr);
      return;
    }
    if (newPassword !== confirmPassword) {
      passwordError.value = new Error('两次输入的新密码不一致。');
      return;
    }
    changingPassword.value = true;
    try {
      await api.changeMyPassword({ oldPassword, newPassword });
      passwordForm.value = { oldPassword: '', newPassword: '', confirmPassword: '' };
      await Promise.all([load(), session.refreshPrincipal().catch(() => {})]);
      ElMessage.success('密码修改成功');
    } catch (cause) {
      passwordError.value = cause;
    } finally {
      changingPassword.value = false;
    }
  }

  return {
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
  };
}
