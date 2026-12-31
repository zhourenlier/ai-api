import { createAdminClient, type AdminClient } from '@project/api-client';
import { flushPromises, shallowMount } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ADMIN_API_KEY } from '../src/app/services';
import { useAdminSessionStore } from '../src/modules/auth/session';
import { useAdminProductStore } from '../src/modules/product/product-store';
import SmsLogsPage from '../src/modules/sms/SmsLogsPage.vue';
import {
  formatSmsProviderLabel,
  formatSmsSceneLabel,
  resolveSmsStatusView,
} from '../src/modules/sms/useSmsLogsPage';

describe('Admin SMS SDK module and SmsLogsPage behavior', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
  });

  it('calls sms logs and product sms setting endpoints with bearer token and product header', async () => {
    const calls: Array<{
      url: string;
      method: string;
      headers: Record<string, string>;
      body?: string;
    }> = [];
    const fetchMock: typeof fetch = vi.fn(async (input, init) => {
      const url = typeof input === 'string' ? input : input.toString();
      const headers = Object.fromEntries(new Headers(init?.headers).entries());
      calls.push({
        url,
        method: init?.method ?? 'GET',
        headers,
        body: typeof init?.body === 'string' ? init.body : undefined,
      });
      return new Response(
        JSON.stringify({
          code: 'OK',
          message: 'ok',
          requestId: 'req-sms-1',
          data: {
            items: [],
            total: 0,
            page: 1,
            pageSize: 20,
            product: {
              signName: '产品签名',
              scenes: {
                login: { templateId: 'SMS_L_1', signName: '' },
                bind: { templateId: '', signName: '' },
              },
            },
            global: {
              provider: 'aliyun',
              signName: '全局签名',
              scenes: {
                login: { templateId: 'SMS_G_L', signName: '' },
                bind: { templateId: 'SMS_G_B', signName: '' },
              },
            },
            effective: {
              login: { signName: '产品签名', templateId: 'SMS_L_1' },
              bind: { signName: '产品签名', templateId: 'SMS_G_B' },
            },
          },
        }),
        { status: 200, headers: { 'content-type': 'application/json' } },
      );
    });

    const client = createAdminClient({
      baseUrl: 'http://admin.local',
      fetch: fetchMock,
      getAccessToken: () => 'admin-jwt',
      getProductKey: () => 'test',
    });

    await client.listSmsLogs({
      phone: '13800138000',
      scene: 'login',
      status: 1,
      provider: 'aliyun',
      messageId: 'msg-1',
      page: 1,
      pageSize: 20,
    });
    const setting = await client.getProductSmsSetting();
    expect(setting.global.provider).toBe('aliyun');

    await client.updateProductSmsSetting({
      signName: '新签名',
      scenes: { login: { templateId: 'SMS_NEW', signName: '' } },
    });

    expect(calls.map((c) => `${c.method} ${c.url}`)).toEqual([
      'GET http://admin.local/admin/v1/sms-logs?phone=13800138000&scene=login&status=1&provider=aliyun&messageId=msg-1&page=1&pageSize=20',
      'GET http://admin.local/admin/v1/product-settings/sms',
      'PATCH http://admin.local/admin/v1/product-settings/sms',
    ]);
    for (const c of calls) {
      expect(c.headers['x-product-key']).toBe('test');
      expect(c.headers['authorization']).toBe('Bearer admin-jwt');
    }
  });

  it('reloads sms logs automatically when currentProductKey changes', async () => {
    const pinia = createPinia();
    setActivePinia(pinia);
    useAdminSessionStore().establish('token', {
      id: 1,
      username: 'root',
      displayName: 'Root',
      permissions: ['product.sms.read', 'product.setting.read', 'product.setting.update'],
    });
    const productStore = useAdminProductStore();
    productStore.options = [
      { id: 1, productKey: 'test', name: 'Test' },
      { id: 2, productKey: 'app2', name: 'App2' },
    ];
    productStore.selectProduct('test');

    const listSmsLogs = vi.fn().mockResolvedValue({
      items: [],
      total: 0,
      page: 1,
      pageSize: 20,
    });
    const mockApi = {
      listSmsLogs,
      getProductSmsSetting: vi.fn(),
      updateProductSmsSetting: vi.fn(),
    } as unknown as AdminClient;

    shallowMount(SmsLogsPage, {
      global: {
        plugins: [pinia],
        provide: { [ADMIN_API_KEY as symbol]: mockApi },
        stubs: {
          ProductContextBanner: true,
          RequestErrorAlert: true,
          ElAlert: true,
          ElButton: true,
          ElDatePicker: true,
          ElDescriptions: true,
          ElDescriptionsItem: true,
          ElDialog: true,
          ElForm: true,
          ElFormItem: true,
          ElInput: true,
          ElOption: true,
          ElPagination: true,
          ElSelect: true,
          ElTable: true,
          ElTableColumn: true,
          ElTag: true,
          ElTooltip: true,
        },
      },
    });

    await flushPromises();
    expect(listSmsLogs).toHaveBeenCalledTimes(1);

    productStore.selectProduct('app2');
    await flushPromises();
    expect(listSmsLogs).toHaveBeenCalledTimes(2);
  });

  it('formats status, scene, and provider labels deterministically', () => {
    expect(resolveSmsStatusView(1)).toEqual({ label: '发送成功', type: 'success' });
    expect(resolveSmsStatusView(2)).toEqual({ label: '重试中', type: 'warning' });
    expect(resolveSmsStatusView(3)).toEqual({ label: '发送失败', type: 'danger' });
    expect(formatSmsSceneLabel('login')).toBe('手机号登录');
    expect(formatSmsSceneLabel('bind')).toBe('绑定手机号');
    expect(formatSmsProviderLabel('aliyun')).toBe('阿里云短信');
    expect(formatSmsProviderLabel('tencent')).toBe('腾讯云短信');
    expect(formatSmsProviderLabel('log')).toBe('日志桩 (log)');
  });
});
