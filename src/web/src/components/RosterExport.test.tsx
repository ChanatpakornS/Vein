import { fireEvent, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { vi } from 'vitest';
import { browser } from '../browser';
import { setLanguage } from '../i18n';
import { RosterScreen } from '../screens/RosterScreen';
import { morning, nursing, units, ward } from '../test/admin';
import { apiError, json } from '../test/fetch';
import { renderAt } from '../test/render';
import { month, night, roster, rosterPath } from '../test/roster';
import { serve, session } from '../test/session';

const manager = session({
  units: [ward.id],
  grants: [{ unitId: ward.id, permissions: ['roster.view', 'roster.manage'] }],
});

const xlsxType = 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet';

function open(status: 'published' | 'draft', replies: Parameters<typeof serve>[0] = {}) {
  return serve({
    'GET /api/v1/session': () => json(manager),
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/shift-types': () => json([morning, night]),
    'GET /api/v1/tracks': () => json([nursing]),
    [`GET ${rosterPath()}`]: () => json(roster({ canManage: true, status })),
    ...replies,
  });
}

describe('AC-51 a Roster Manager exports a published month', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('AC-51 downloads the month as Excel, in the reader’s language', async () => {
    const save = vi.spyOn(browser, 'save').mockImplementation(() => undefined);
    const langs: (string | null)[] = [];
    const seen = open('published', {
      [`GET ${rosterPath()}/export`]: (request) => {
        langs.push(new URL(request.url).searchParams.get('lang'));
        return json({ fileName: 'Ward 5 2026-11.xlsx', file: 'UEsDBA==' });
      },
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    await userEvent.click(
      await screen.findByRole('button', { name: 'Download the roster as Excel' }),
    );
    await waitFor(() => {
      expect(save).toHaveBeenCalledWith('Ward 5 2026-11.xlsx', 'UEsDBA==', xlsxType);
    });
    expect(seen.some((r) => r.path === `${rosterPath()}/export`)).toBe(true);
    expect(langs).toEqual(['en']);
  });

  it('AC-51 asks a Thai reader’s file in Thai', async () => {
    setLanguage('th');
    const save = vi.spyOn(browser, 'save').mockImplementation(() => undefined);
    const langs: (string | null)[] = [];
    open('published', {
      [`GET ${rosterPath()}/export`]: (request) => {
        langs.push(new URL(request.url).searchParams.get('lang'));
        return json({ fileName: 'วอร์ด 5 2569-11.xlsx', file: 'UEsDBA==' });
      },
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    await userEvent.click(
      await screen.findByRole('button', { name: 'ดาวน์โหลดตารางเวรเป็นไฟล์ Excel' }),
    );
    await waitFor(() => {
      expect(save).toHaveBeenCalledWith('วอร์ด 5 2569-11.xlsx', 'UEsDBA==', xlsxType);
    });
    expect(langs).toEqual(['th']);
  });

  it('AC-51 offers no export of a Draft', async () => {
    open('draft');
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    expect(await screen.findByText(/Draft/)).toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Download the roster as Excel' }),
    ).not.toBeInTheDocument();
  });

  it('AC-51 says why the export cannot be had', async () => {
    open('published', {
      [`GET ${rosterPath()}/export`]: () => apiError(409, 'roster_not_published'),
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    await userEvent.click(
      await screen.findByRole('button', { name: 'Download the roster as Excel' }),
    );
    expect(await screen.findByRole('alert')).toHaveTextContent(
      "The unit's roster for that month is not published yet.",
    );
  });

  it('AC-51 says when the file could not be saved', async () => {
    vi.spyOn(browser, 'save').mockImplementation(() => {
      throw new Error('no download');
    });
    open('published', {
      [`GET ${rosterPath()}/export`]: () =>
        json({ fileName: 'Ward 5 2026-11.xlsx', file: 'UEsDBA==' }),
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    await userEvent.click(
      await screen.findByRole('button', { name: 'Download the roster as Excel' }),
    );
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'The roster file could not be saved. Please try again.',
    );
  });

  it('AC-51 a double click exports once', async () => {
    const save = vi.spyOn(browser, 'save').mockImplementation(() => undefined);
    const seen = open('published', {
      [`GET ${rosterPath()}/export`]: () =>
        json({ fileName: 'Ward 5 2026-11.xlsx', file: 'UEsDBA==' }),
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const button = await screen.findByRole('button', { name: 'Download the roster as Excel' });
    fireEvent.click(button);
    fireEvent.click(button);
    await waitFor(() => {
      expect(save).toHaveBeenCalled();
    });
    await waitFor(() => {
      expect(button).toBeEnabled();
    });
    expect(seen.filter((r) => r.path === `${rosterPath()}/export`)).toHaveLength(1);
    expect(save).toHaveBeenCalledTimes(1);
  });
});
