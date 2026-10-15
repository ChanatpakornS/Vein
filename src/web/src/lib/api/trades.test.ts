import { ApiError } from './client';
import { reportOf } from './trades';

describe('AC-38 reading the checks a refusal carries', () => {
  const result = { rule: 'consecutive', side: 'taker', severity: 'block', passed: false };

  it('AC-38 reads a report whose results give their optional fields as strings', () => {
    const report = {
      outcome: 'block',
      results: [{ ...result, detail: 'x', actual: '20', limit: '12', measure: 'hours' }],
    };
    expect(reportOf(new ApiError(409, 'blocked', { report }))).toEqual(report);
  });

  it('AC-38 ignores a report whose result gives an optional field that is not a string', () => {
    for (const key of ['detail', 'actual', 'limit', 'measure']) {
      const report = { outcome: 'block', results: [{ ...result, [key]: 20 }] };
      expect(reportOf(new ApiError(409, 'blocked', { report }))).toBeUndefined();
    }
  });
});
