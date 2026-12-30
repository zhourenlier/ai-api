import { createAdminClient } from '@project/api-client';
import { describe, expect, it, vi } from 'vitest';

describe('Admin points SDK module (2-decimal support & yearly logs)', () => {
  it('calls points setting, user buckets, 2-decimal grant, and yearly point logs with product header', async () => {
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
          requestId: 'req-pt-1',
          data: {
            activityMaxPoints: 500.25,
            activityExpireDays: 15,
            actualPoints: 12.55,
            userPoints: {
              userId: 9,
              availableBalance: 112.55,
              permanentBalance: 100,
              temporaryBalance: 12.55,
              activityBalance: 12.55,
              pendingDeduct: 0,
              nearestExpirePoints: 12.55,
              buckets: [],
            },
            items: [],
            total: 0,
            page: 1,
            pageSize: 20,
          },
        }),
        { status: 200, headers: { 'content-type': 'application/json' } },
      );
    });

    const client = createAdminClient({
      baseUrl: 'http://admin.local',
      fetch: fetchMock,
      getAccessToken: () => 'admin-jwt',
      getProductKey: () => 'demo_app',
    });

    const setting = await client.getPointsSetting();
    expect(setting.activityMaxPoints).toBe(500.25);

    await client.updatePointsSetting({ activityMaxPoints: 888.88, activityExpireDays: 30 });
    await client.getUserPoints(9, { includeInactive: true, page: 2, pageSize: 50 });
    const grantRes = await client.grantUserPoints({
      userId: 9,
      pointType: 2,
      bizType: 4,
      points: 12.55,
      expireDays: 0,
      remark: '活动奖励',
    });
    expect(grantRes.actualPoints).toBe(12.55);

    await client.deductUserPoints({
      userId: 9,
      points: 5.25,
      allowPartial: true,
      remark: '风控核减',
    });

    await client.listPointLogs({
      userId: 9,
      year: 2026,
      bizType: 5,
      direction: 2,
      idempotencyKey: 'idem-01',
      page: 1,
      pageSize: 20,
    });

    await client.listPointOps({
      userId: 9,
      opType: 1,
      status: 1,
      idempotencyKey: 'idem-op-1',
      page: 1,
      pageSize: 20,
    });

    await client.requeuePointOp(42);

    expect(calls.map((c) => `${c.method} ${c.url}`)).toEqual([
      'GET http://admin.local/admin/v1/product-settings/points',
      'PATCH http://admin.local/admin/v1/product-settings/points',
      'GET http://admin.local/admin/v1/product-users/9/points?includeInactive=true&page=2&pageSize=50',
      'POST http://admin.local/admin/v1/point-grants',
      'POST http://admin.local/admin/v1/point-deductions',
      'GET http://admin.local/admin/v1/point-logs?userId=9&year=2026&bizType=5&direction=2&idempotencyKey=idem-01&page=1&pageSize=20',
      'GET http://admin.local/admin/v1/point-ops?userId=9&opType=1&status=1&idempotencyKey=idem-op-1&page=1&pageSize=20',
      'POST http://admin.local/admin/v1/point-ops/42/requeue',
    ]);
    const deductCall = calls.find((c) => c.url.endsWith('/point-deductions'));
    expect(JSON.parse(deductCall?.body ?? '{}')).toEqual({
      userId: 9,
      points: 5.25,
      allowPartial: true,
      remark: '风控核减',
    });
    for (const c of calls) {
      expect(c.headers['x-product-key']).toBe('demo_app');
      expect(c.headers['authorization']).toBe('Bearer admin-jwt');
    }
  });
});
