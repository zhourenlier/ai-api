import { describe, expect, it } from 'vitest';
import {
  centsToYuan,
  formatMembershipDuration,
  formatPriceCents,
  parseParamsJson,
  yuanToCents,
} from '../src/modules/plan/plan-form';

describe('plan-form helpers', () => {
  it('converts yuan and cents without floating-point drift', () => {
    expect(yuanToCents(19.9)).toBe(1990);
    expect(yuanToCents(0.01)).toBe(1);
    expect(yuanToCents(-5)).toBe(0);
    expect(centsToYuan(1990)).toBe(19.9);
    expect(formatPriceCents(1990, 'CNY')).toBe('¥19.90');
    expect(formatPriceCents(999, 'USD')).toBe('USD 9.99');
  });

  it('validates params JSON as a plain object only', () => {
    expect(parseParamsJson('')).toEqual({ ok: true, value: {} });
    expect(parseParamsJson('{"highlight": true}')).toEqual({
      ok: true,
      value: { highlight: true },
    });
    expect(parseParamsJson('[1, 2, 3]').ok).toBe(false);
    expect(parseParamsJson('"text"').ok).toBe(false);
    expect(parseParamsJson('{invalid').ok).toBe(false);
  });

  it('formats membership durations cleanly', () => {
    expect(formatMembershipDuration('lifetime', 0)).toBe('永久有效');
    expect(formatMembershipDuration('day', 7)).toBe('7 天');
    expect(formatMembershipDuration('month', 3)).toBe('3 个月');
    expect(formatMembershipDuration('year', 1)).toBe('1 年');
  });
});
