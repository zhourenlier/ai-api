import { describe, expect, it, vi } from 'vitest';
import { createMemoryPlatform, createWebSdk, PLAN_TYPE } from '../packages/api-client/src';

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

describe('web sdk plan module', () => {
  it('fetches active plans by PLAN_TYPE and single plan detail with X-Product-Key', async () => {
    const fetcher = vi
      .fn<typeof fetch>()
      .mockResolvedValueOnce(
        jsonResponse({
          code: 'OK',
          message: 'plans loaded',
          requestId: 'req-plan-list',
          data: {
            items: [
              {
                id: 10,
                planType: PLAN_TYPE.MEMBERSHIP,
                code: 'vip_month',
                name: '月度会员',
                subtitle: '每日仅需 ¥0.66',
                badge: '推荐',
                currency: 'CNY',
                priceCents: 1990,
                originalPriceCents: 2990,
                sortOrder: 10,
                paymentConfig: { iosProductId: 'com.demo.vip.month', autoRenew: true },
                membershipInfo: {
                  level: 1,
                  durationUnit: 'month',
                  durationValue: 1,
                  bonusPoints: 100,
                },
                params: { theme: 'gold' },
              },
            ],
          },
        }),
      )
      .mockResolvedValueOnce(
        jsonResponse({
          code: 'OK',
          message: 'plan loaded',
          requestId: 'req-plan-detail',
          data: {
            id: 10,
            planType: PLAN_TYPE.MEMBERSHIP,
            code: 'vip_month',
            name: '月度会员',
            subtitle: '每日仅需 ¥0.66',
            badge: '推荐',
            currency: 'CNY',
            priceCents: 1990,
            originalPriceCents: 2990,
            sortOrder: 10,
            paymentConfig: { iosProductId: 'com.demo.vip.month', autoRenew: true },
            membershipInfo: {
              level: 1,
              durationUnit: 'month',
              durationValue: 1,
              bonusPoints: 100,
            },
            params: { theme: 'gold' },
          },
        }),
      );

    const sdk = createWebSdk({
      baseUrl: 'http://localhost:8000',
      productKey: 'demo_app',
      encryption: 'off',
      platform: createMemoryPlatform({ fetcher }),
    });

    const list = await sdk.plan.list(PLAN_TYPE.MEMBERSHIP);
    expect(list).toHaveLength(1);
    expect(list[0]?.code).toBe('vip_month');
    expect(String(fetcher.mock.calls[0]?.[0])).toBe('http://localhost:8000/api/v1/plans?type=1');
    const listHeaders = new Headers(fetcher.mock.calls[0]?.[1]?.headers);
    expect(listHeaders.get('X-Product-Key')).toBe('demo_app');

    const detail = await sdk.plan.get(10);
    expect(detail.id).toBe(10);
    expect(detail.paymentConfig.iosProductId).toBe('com.demo.vip.month');
    expect(String(fetcher.mock.calls[1]?.[0])).toBe('http://localhost:8000/api/v1/plans/10');
  });
});
