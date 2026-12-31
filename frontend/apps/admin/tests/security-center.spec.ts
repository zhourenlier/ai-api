import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { AdminClient, AdminSecurityStatus, Principal } from '@project/api-client';
import { useAdminSessionStore } from '../src/modules/auth/session';
import {
  useSecurityCenterPage,
  validateAdminPasswordStrength,
} from '../src/modules/security/useSecurityCenterPage';

vi.mock('qrcode', () => ({
  default: {
    toDataURL: vi.fn().mockResolvedValue('data:image/png;base64,MOCK_QR'),
  },
}));

const samplePrincipal: Principal = {
  id: 1,
  username: 'root',
  displayName: 'Root',
  totpEnabled: false,
  passwordExpired: false,
  passwordAgeDays: 5,
  passwordMaxAgeDays: 90,
  permissions: [],
};

const sampleStatus: AdminSecurityStatus = {
  totpEnabled: false,
  passwordChangedAt: '2026-12-25T00:00:00Z',
  passwordAgeDays: 5,
  passwordMaxAgeDays: 90,
  passwordExpired: false,
  ipWhitelistEnabled: false,
};

function makeApi(overrides: Partial<AdminClient> = {}): AdminClient {
  return {
    login: vi.fn(),
    loginTotp: vi.fn(),
    me: vi.fn().mockResolvedValue(samplePrincipal),
    getMySecurity: vi.fn().mockResolvedValue(sampleStatus),
    changeMyPassword: vi.fn().mockResolvedValue({}),
    setupMyTotp: vi.fn().mockResolvedValue({
      secret: 'JBSWY3DPEHPK3PXP',
      otpauthUri: 'otpauth://totp/ProjectAdmin:root?secret=JBSWY3DPEHPK3PXP&issuer=ProjectAdmin',
      issuer: 'ProjectAdmin',
    }),
    enableMyTotp: vi.fn().mockResolvedValue({ ...sampleStatus, totpEnabled: true }),
    disableMyTotp: vi.fn().mockResolvedValue({ ...sampleStatus, totpEnabled: false }),
    ...overrides,
  } as unknown as AdminClient;
}

describe('Admin security center & 2FA login', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
  });

  it('validates password strength rules (min 12 chars + 3 of 4 classes)', () => {
    expect(validateAdminPasswordStrength('Short1!a')).toContain('12 位');
    expect(validateAdminPasswordStrength('alllowercasepassword')).toContain('3 类');
    expect(validateAdminPasswordStrength('OnlyLettersAnd1234')).toBe('');
    expect(validateAdminPasswordStrength('StrongPass!2026')).toBe('');
  });

  it('supports 2-step TOTP login without establishing session on challenge response', async () => {
    const api = makeApi({
      login: vi.fn().mockResolvedValue({
        requiresTotp: true,
        challengeToken: 'challenge-xyz',
      }),
      loginTotp: vi.fn().mockResolvedValue({
        accessToken: 'jwt-after-totp',
        admin: { ...samplePrincipal, totpEnabled: true },
      }),
    });
    const session = useAdminSessionStore();
    session.configureClient(api);

    const step1 = await session.login({ username: 'root', password: 'StrongPass!2026' });
    expect(step1).toEqual({ requiresTotp: true, challengeToken: 'challenge-xyz' });
    expect(session.isAuthenticated).toBe(false);

    await session.loginTotp({ challengeToken: 'challenge-xyz', totpCode: '123456' });
    expect(session.isAuthenticated).toBe(true);
    expect(session.accessToken).toBe('jwt-after-totp');
  });

  it('loads security status, generates QR setup, enables & disables TOTP, and changes password', async () => {
    const api = makeApi();
    const session = useAdminSessionStore();
    session.configureClient(api);
    session.establish('token-1', samplePrincipal);

    const page = useSecurityCenterPage(api, session);
    await page.load();
    expect(page.status.value?.totpEnabled).toBe(false);

    await page.startTotpSetup();
    expect(page.setupInfo.value?.secret).toBe('JBSWY3DPEHPK3PXP');
    expect(page.qrDataUrl.value).toBe('data:image/png;base64,MOCK_QR');

    page.enableCode.value = '654321';
    await page.confirmEnableTotp();
    expect(api.enableMyTotp).toHaveBeenCalledWith({ totpCode: '654321' });
    expect(page.status.value?.totpEnabled).toBe(true);
    expect(page.setupInfo.value).toBeNull();

    page.openDisableDialog();
    page.disablePassword.value = 'StrongPass!2026';
    page.disableCode.value = '111222';
    await page.confirmDisableTotp();
    expect(api.disableMyTotp).toHaveBeenCalledWith({
      password: 'StrongPass!2026',
      totpCode: '111222',
    });
    expect(page.status.value?.totpEnabled).toBe(false);

    page.passwordForm.value = {
      oldPassword: 'StrongPass!2026',
      newPassword: 'NewStrongPass#2026',
      confirmPassword: 'NewStrongPass#2026',
    };
    await page.submitChangePassword();
    expect(api.changeMyPassword).toHaveBeenCalledWith({
      oldPassword: 'StrongPass!2026',
      newPassword: 'NewStrongPass#2026',
    });
    expect(page.passwordForm.value.newPassword).toBe('');
  });
});
