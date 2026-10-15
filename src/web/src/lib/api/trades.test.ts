import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { renderHook } from '@testing-library/react';
import { createElement, type ReactNode } from 'react';
import { ApiError } from './client';
import { reportOf, useTradeChange } from './trades';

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

describe('a trade’s change', () => {
  it('reloads every trade query, the listing views and the notices, whether it goes through or not', async () => {
    const client = new QueryClient();
    const reloaded = vi.spyOn(client, 'invalidateQueries');
    const { result } = renderHook(
      () =>
        useTradeChange((refused: boolean) =>
          refused ? Promise.reject(new ApiError(409, 'already_decided')) : Promise.resolve('done'),
        ),
      {
        wrapper: ({ children }: { children: ReactNode }) =>
          createElement(QueryClientProvider, { client }, children),
      },
    );
    await expect(result.current.mutateAsync(false)).resolves.toBe('done');
    await expect(result.current.mutateAsync(true)).rejects.toThrow(ApiError);
    expect(reloaded.mock.calls.map(([filters]) => filters?.queryKey)).toEqual([
      ['trades'],
      ['veins'],
      ['notifications'],
      ['trades'],
      ['veins'],
      ['notifications'],
    ]);
  });
});
