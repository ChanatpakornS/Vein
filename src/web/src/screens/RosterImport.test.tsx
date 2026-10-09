import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { ImportedShift, Roster, RosterImportResult, Shift } from '../api/roster';
import { maxRosterFileBytes } from '../api/roster';
import { browser } from '../browser';
import { i18n, languages, setLanguage } from '../i18n';
import { addMonths } from '../i18n/format';
import { morning, nursing, units, ward } from '../test/admin';
import { apiError, json, type Reply } from '../test/fetch';
import { renderAt } from '../test/render';
import { ann, me, month, night, roster, rosterPath, shift } from '../test/roster';
import { serve, session } from '../test/session';
import { RosterScreen } from './RosterScreen';

// The fixture's month is plain data given in the URL, so no test here reads
// the clock or goes out of date.

const manager = session({
  units: [ward.id],
  grants: [{ unitId: ward.id, permissions: ['roster.view', 'roster.manage'] }],
});
const xlsx = new File([new Uint8Array([0x50, 0x4b, 0x03, 0x04])], 'roster.xlsx');
const importPath = `${rosterPath()}/import`;
// bo held shifts in Ward 5 but is no longer a member of it.
const bo = {
  ...ann,
  id: '00000000-0000-4000-8000-000000000035',
  staffId: 'N0009',
  name: 'Bo',
  member: false,
};

// open serves Ward 5's November, as current() is at each read, to its
// Roster Manager, and the given replies.
function open(replies: Record<string, Reply>, current: () => Roster = () => managed()) {
  return serve({
    'GET /api/v1/org': () =>
      json({ name: 'Wattana', slug: 'wattana', defaultLanguage: 'th', timeZone: 'Asia/Bangkok' }),
    'GET /api/v1/session': () => json(manager),
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/shift-types': () => json([morning, night]),
    'GET /api/v1/tracks': () => json([nursing]),
    [`GET ${rosterPath()}`]: () => json(current()),
    ...replies,
  });
}

function managed(overrides: Partial<Roster> = {}): Roster {
  return roster({ canManage: true, ...overrides });
}

// imported is s as an import's preview lists it.
function imported(s: Shift): ImportedShift {
  return {
    date: s.date,
    shiftTypeId: s.shiftTypeId,
    ...(s.holderId ? { holderId: s.holderId } : {}),
    startsAt: s.startsAt,
    endsAt: s.endsAt,
  };
}

function result(overrides: Partial<RosterImportResult> = {}): RosterImportResult {
  return {
    applied: false,
    status: 'published',
    revision: 3,
    addedCount: 0,
    removedCount: 0,
    kept: 2,
    added: [],
    removed: [],
    problemCount: 0,
    problems: [],
    conflictCount: 0,
    conflicts: [],
    planFingerprint: 'plan-1',
    ...overrides,
  };
}

// answer replies to a preview with preview, and to an import with applied.
function answer(preview: () => Response, applied: () => Response = () => json(result())): Reply {
  return async (request) => {
    const body: unknown = await request.json();
    return typeof body === 'object' && body !== null && 'apply' in body && body.apply === true
      ? applied()
      : preview();
  };
}

async function choose(file: File = xlsx) {
  await userEvent.upload(await screen.findByLabelText('Roster file'), file);
}

async function check(file: File = xlsx) {
  await choose(file);
  await userEvent.click(screen.getByRole('button', { name: 'Check the file' }));
}

function items(list: HTMLElement): (string | null)[] {
  return within(list)
    .getAllByRole('listitem')
    .map((li) => li.textContent);
}

describe('AC-13 a Roster Manager imports a month from Excel', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('downloads the month’s template and keeps no copy of it', async () => {
    const save = vi.spyOn(browser, 'save').mockImplementation(() => undefined);
    open({
      [`GET ${rosterPath()}/template`]: () =>
        json({ fileName: 'Ward 5 2026-11.xlsx', file: 'UEsDBA==' }),
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const download = await screen.findByRole('button', { name: 'Download the month’s template' });
    await userEvent.click(download);
    await waitFor(() => {
      expect(save).toHaveBeenCalledWith(
        'Ward 5 2026-11.xlsx',
        'UEsDBA==',
        'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
      );
    });
    await waitFor(() => {
      expect(download).toBeEnabled();
    });
  });

  it('shows why the template cannot be had', async () => {
    open({ [`GET ${rosterPath()}/template`]: () => apiError(403, 'forbidden') });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    await userEvent.click(
      await screen.findByRole('button', { name: 'Download the month’s template' }),
    );
    expect(await screen.findByRole('alert')).toBeInTheDocument();
  });

  it('checks a file, lists the rows and days it leaves out, and imports it as checked', async () => {
    const added = shift('00000000-0000-4000-8000-000000000053', ann.id, morning, 3);
    const seen = open({
      [`POST ${importPath}`]: answer(
        () =>
          json(
            result({
              addedCount: 1,
              added: [imported(added)],
              problemCount: 3,
              problems: [
                { line: 2, column: 'E', day: 3, code: 'shift_overlap' },
                { line: 3, column: 'A', code: 'staff_id_unknown' },
              ],
            }),
          ),
        () =>
          json(
            result({
              applied: true,
              revision: 4,
              addedCount: 1,
              added: [imported(added)],
              planFingerprint: 'plan-1',
            }),
          ),
      ),
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    await check();
    const preview = await screen.findByRole('region', { name: 'What the file does' });
    expect(preview).toHaveTextContent('1 shifts to add, 0 to remove, 2 unchanged.');
    expect(
      within(preview).getByRole('heading', {
        name: '3 rows or days are left out; the roster keeps their shifts as they are:',
      }),
    ).toBeInTheDocument();
    expect(
      within(preview).getByText('Line 2, E: overlaps another shift of the same person'),
    ).toBeInTheDocument();
    expect(within(preview).getByText('Line 3, A: no one has this staff ID')).toBeInTheDocument();
    expect(within(preview).getByText('…and 1 more.')).toBeInTheDocument();
    expect(within(preview).getByText('Ann · Tue, Nov 3, 2026 · ช')).toBeInTheDocument();
    await userEvent.click(within(preview).getByRole('button', { name: 'Import into the roster' }));
    expect(await screen.findByRole('status')).toHaveTextContent(
      'Imported: 1 added, 0 removed, 2 unchanged.',
    );
    expect(screen.queryByRole('region', { name: 'What the file does' })).not.toBeInTheDocument();
    const sent = seen.filter((r) => r.path === importPath).map((r) => r.body);
    expect(sent).toEqual([
      { file: 'UEsDBA==', apply: false, revision: 0 },
      { file: 'UEsDBA==', apply: true, revision: 3, planFingerprint: 'plan-1' },
    ]);
    await waitFor(() => {
      expect(seen.filter((r) => r.path === rosterPath())).toHaveLength(2);
    });
  });

  it('names every problem in words, and one it does not know in general words', async () => {
    const problems = [
      ['staff_id_invalid', 'not a staff ID'],
      ['staff_id_missing', 'no staff ID'],
      ['staff_id_repeated', 'this staff ID is on an earlier line too'],
      ['staff_id_unknown', 'no one has this staff ID'],
      ['holder_inactive', 'this person is switched off'],
      ['not_member', 'this person is not a member of the unit'],
      ['day_outside_month', 'the month has no such day'],
      ['too_many_codes', 'at most 3 shifts a day'],
      ['code_unknown', 'no shift type of the person’s track has this code here'],
      ['shift_overlap', 'overlaps another shift of the same person'],
      ['something_new', 'this cell cannot be used'],
    ];
    open({
      [`POST ${importPath}`]: () =>
        json({
          ...result({ problemCount: problems.length + 1 }),
          problems: [
            ...problems.map(([code], i) => ({ line: i + 2, column: 'C', day: 1, code })),
            { line: 20, column: '', code: 'cell_outside_template' },
          ],
        }),
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    await check();
    const preview = await screen.findByRole('region', { name: 'What the file does' });
    const list = within(preview).getByRole('list');
    expect(items(list)).toEqual([
      ...problems.map(([, text], i) => `Line ${String(i + 2)}, C: ${text ?? ''}`),
      'Line 20, the whole row: something is past the month’s last day',
    ]);
  });

  it('says a file changes nothing, rather than offer to import it', async () => {
    open({ [`POST ${importPath}`]: answer(() => json(result())) });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    await check();
    expect(await screen.findByText('The file changes nothing in the roster.')).toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Import into the roster' }),
    ).not.toBeInTheDocument();
  });

  it.each([
    [{ column: 'AG', want: 0 }, 'AG1 should be empty'],
    [{ column: 'G', want: 5 }, 'G1 should read 5'],
  ])(
    'names the header cell of another month’s template and what it should hold',
    async (params, text) => {
      open({
        [`POST ${importPath}`]: () => apiError(422, 'roster_header_invalid', params),
      });
      renderAt(<RosterScreen />, `/roster?month=${month}`);
      await check();
      expect(await screen.findByRole('alert')).toHaveTextContent(text);
    },
  );

  it('forgets the last file’s refusal once another file is chosen or the month changes', async () => {
    const next = addMonths(month, 1);
    open({
      [`POST ${importPath}`]: () => apiError(422, 'import_unreadable'),
      [`GET ${rosterPath(next)}`]: () => json(managed({ month: next, shifts: [] })),
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    await check();
    expect(await screen.findByRole('alert')).toBeInTheDocument();
    await choose(new File([new Uint8Array([1])], 'other.xlsx'));
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Check the file' }));
    expect(await screen.findByRole('alert')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Next month' }));
    expect(await screen.findByLabelText('Roster file')).toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('refuses a file too large to send, without sending it', async () => {
    const seen = open({});
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    await choose(new File([new Uint8Array(maxRosterFileBytes + 1)], 'big.xlsx'));
    expect(screen.getByText(/This file is too large/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Check the file' })).toBeDisabled();
    expect(seen.filter((r) => r.path === importPath)).toHaveLength(0);
  });

  it('saves the template asked for even when the month changes while it is fetched', async () => {
    const save = vi.spyOn(browser, 'save').mockImplementation(() => undefined);
    const next = addMonths(month, 1);
    let send: (r: Response) => void = () => undefined;
    open({
      [`GET ${rosterPath()}/template`]: () =>
        new Promise<Response>((resolve) => {
          send = resolve;
        }),
      [`GET ${rosterPath(next)}`]: () => json(managed({ month: next, shifts: [] })),
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    await userEvent.click(
      await screen.findByRole('button', { name: 'Download the month’s template' }),
    );
    await userEvent.click(screen.getByRole('button', { name: 'Next month' }));
    expect(await screen.findByLabelText('Roster file')).toBeInTheDocument();
    send(json({ fileName: 'Ward 5 2026-11.xlsx', file: 'UEsDBA==' }));
    await waitFor(() => {
      expect(save).toHaveBeenCalledWith(
        'Ward 5 2026-11.xlsx',
        'UEsDBA==',
        'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
      );
    });
  });

  it('says the template could not be saved, and keeps no copy of it', async () => {
    const save = vi.spyOn(browser, 'save').mockImplementation(() => {
      throw new Error('blocked');
    });
    open({
      [`GET ${rosterPath()}/template`]: () =>
        json({ fileName: 'Ward 5 2026-11.xlsx', file: 'UEsDBA==' }),
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const download = await screen.findByRole('button', { name: 'Download the month’s template' });
    await userEvent.click(download);
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'The template could not be saved. Please try again.',
    );
    expect(save).toHaveBeenCalledOnce();
    await waitFor(() => {
      expect(download).toBeEnabled();
    });
    save.mockImplementation(() => undefined);
    await userEvent.click(download);
    await waitFor(() => {
      expect(save).toHaveBeenCalledTimes(2);
    });
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('ties the too-large refusal to the file input as an alert', async () => {
    open({});
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    await choose(new File([new Uint8Array(maxRosterFileBytes + 1)], 'big.xlsx'));
    const alert = screen.getByRole('alert');
    expect(alert).toHaveTextContent(/This file is too large/);
    const input = screen.getByLabelText('Roster file');
    expect(input).toHaveAttribute('aria-invalid', 'true');
    expect(input).toHaveAccessibleDescription(alert.textContent);
    await choose();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(screen.getByLabelText('Roster file')).not.toHaveAttribute('aria-invalid');
  });

  it('announces the preview’s counts when the check is done', async () => {
    open({ [`POST ${importPath}`]: answer(() => json(result())) });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    await check();
    const preview = await screen.findByRole('region', { name: 'What the file does' });
    expect(within(preview).getByText('0 shifts to add, 0 to remove, 2 unchanged.')).toHaveAttribute(
      'aria-live',
      'polite',
    );
  });

  // Every code the import route can refuse with, and its parameters.
  const refusals: { code: string; status: number; params?: Record<string, unknown> }[] = [
    { code: 'bad_request', status: 400 },
    { code: 'bad_origin', status: 403 },
    { code: 'unsupported_media_type', status: 415 },
    { code: 'forbidden', status: 403 },
    { code: 'not_found', status: 404 },
    { code: 'payload_too_large', status: 413 },
    { code: 'import_unreadable', status: 422 },
    { code: 'import_empty', status: 422 },
    { code: 'import_too_large', status: 422, params: { max: 5000 } },
    { code: 'roster_header_invalid', status: 422, params: { column: 'G', want: 5 } },
    { code: 'month_invalid', status: 422 },
    { code: 'internal', status: 500 },
    { code: 'unavailable', status: 503 },
  ];

  it.each(languages.flatMap((lng) => refusals.map((r) => ({ lng, ...r }))))(
    'shows the import route’s refusal in $lng: $code',
    async ({ lng, code, status, params }) => {
      setLanguage(lng);
      open({ [`POST ${importPath}`]: () => apiError(status, code, params) });
      renderAt(<RosterScreen />, `/roster?month=${month}`);
      await userEvent.upload(await screen.findByLabelText(i18n.t('roster.file', { lng })), xlsx);
      await userEvent.click(screen.getByRole('button', { name: i18n.t('roster.check', { lng }) }));
      const key = i18n.exists(`roster.errors.${code}`, { lng })
        ? `roster.errors.${code}`
        : `error.${code}`;
      expect(i18n.exists(key, { lng })).toBe(true);
      const want = i18n.t(key, { lng, ...params });
      expect(want).not.toMatch(/{{|}}/);
      expect(await screen.findByRole('alert')).toHaveTextContent(want);
    },
  );

  it.each([
    ['import_empty', undefined, 'The roster file has no row of people below its first row.'],
    ['import_too_large', { max: 5000 }, 'A roster file has at most 5000 rows of people.'],
  ] as const)('words %s for a roster file, not a list of people', async (code, params, text) => {
    open({ [`POST ${importPath}`]: () => apiError(422, code, params) });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    await check();
    expect(await screen.findByRole('alert')).toHaveTextContent(text);
  });

  it('is offered only to a Roster Manager', async () => {
    open({}, () => roster({ canManage: false }));
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    expect(await screen.findByRole('region', { name: 'The unit’s month' })).toBeInTheDocument();
    expect(screen.queryByLabelText('Roster file')).not.toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Download the month’s template' }),
    ).not.toBeInTheDocument();
  });
});

describe('AC-16 a re-import of a published roster', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('previews the removals first, former members’ first, then the traded shifts it keeps', async () => {
    const mine = roster().shifts[0];
    const bos = shift('00000000-0000-4000-8000-000000000054', bo.id, morning, 5);
    const traded = {
      ...shift('00000000-0000-4000-8000-000000000052', me.id, morning, 2),
      traded: true,
    };
    const vacancy: Shift = {
      ...shift('00000000-0000-4000-8000-000000000055', '', night, 4),
    };
    delete vacancy.holderId;
    const current = () =>
      managed({ people: [...roster().people, bo], shifts: [...roster().shifts, bos] });
    open(
      {
        [`POST ${importPath}`]: answer(() =>
          json(
            result({
              addedCount: 1,
              added: [imported(shift('00000000-0000-4000-8000-000000000056', ann.id, night, 6))],
              removedCount: 2,
              removed: mine ? [imported(mine), imported(bos)] : [],
              kept: 0,
              conflictCount: 3,
              conflicts: [traded, vacancy],
            }),
          ),
        ),
      },
      current,
    );
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    await check();
    const preview = await screen.findByRole('region', { name: 'What the file does' });
    expect(
      within(preview)
        .getAllByRole('heading')
        .map((h) => h.textContent),
    ).toEqual([
      'To remove',
      'Traded shifts and open shifts the file would change; they stay as they are:',
      'To add',
    ]);
    expect(within(preview).getAllByRole('list').map(items)).toEqual([
      ['Bo (no longer a member) · Thu, Nov 5, 2026 · ช', `${me.name} · Sun, Nov 1, 2026 · ด`],
      [`${me.name} · Mon, Nov 2, 2026 · ช`, 'Open shift · Wed, Nov 4, 2026 · ด'],
      ['Ann · Fri, Nov 6, 2026 · ด'],
    ]);
    expect(within(preview).getByText('…and 1 more.')).toBeInTheDocument();
  });

  it('names a holder it does not know as unknown, not as a former member', async () => {
    const stranger = shift(
      '00000000-0000-4000-8000-000000000058',
      '00000000-0000-4000-8000-000000000099',
      morning,
      7,
    );
    const bos = shift('00000000-0000-4000-8000-000000000054', bo.id, morning, 5);
    open(
      {
        [`POST ${importPath}`]: answer(() =>
          json(
            result({
              removedCount: 2,
              removed: [imported(stranger), imported(bos)],
              kept: 0,
            }),
          ),
        ),
      },
      () => managed({ people: [...roster().people, bo], shifts: [...roster().shifts, bos] }),
    );
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    await check();
    const preview = await screen.findByRole('region', { name: 'What the file does' });
    expect(items(within(preview).getByRole('list'))).toEqual([
      'Bo (no longer a member) · Thu, Nov 5, 2026 · ช',
      'Unknown person · Sat, Nov 7, 2026 · ช',
    ]);
  });

  it('asks for a new check when the check is of a later revision, and reloads the roster', async () => {
    const mine = roster().shifts[0];
    let revision = 3;
    const seen = open(
      {
        [`POST ${importPath}`]: answer(() => {
          revision = 5;
          return json(
            result({
              revision: 5,
              removedCount: 1,
              removed: mine ? [imported(mine)] : [],
              kept: 1,
            }),
          );
        }),
      },
      () => managed({ revision }),
    );
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    await check();
    const preview = await screen.findByRole('region', { name: 'What the file does' });
    await waitFor(() => {
      expect(seen.filter((r) => r.path === rosterPath())).toHaveLength(2);
    });
    expect(
      await within(preview).findByRole('button', { name: 'Import into the roster' }),
    ).toBeEnabled();
  });

  it('shows a check of a later revision than the roster on screen as one to check again', async () => {
    const mine = roster().shifts[0];
    open(
      {
        [`POST ${importPath}`]: answer(() =>
          json(
            result({
              revision: 5,
              removedCount: 1,
              removed: mine ? [imported(mine)] : [],
              kept: 1,
            }),
          ),
        ),
      },
      () => managed({ revision: 3 }),
    );
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    await check();
    const preview = await screen.findByRole('region', { name: 'What the file does' });
    expect(
      await within(preview).findByText(
        'The roster changed since the file was checked. Check the file again.',
      ),
    ).toBeInTheDocument();
    expect(
      within(preview).queryByRole('button', { name: 'Import into the roster' }),
    ).not.toBeInTheDocument();
  });

  it('is refused if the roster changed since the check, and asks for a new check', async () => {
    const mine = roster().shifts[0];
    let applied = 0;
    const seen = open({
      [`POST ${importPath}`]: answer(
        () =>
          json(
            result({
              removedCount: 1,
              removed: mine ? [imported(mine)] : [],
              kept: 1,
            }),
          ),
        () => {
          applied++;
          return apiError(409, 'roster_stale');
        },
      ),
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    await check();
    const preview = await screen.findByRole('region', { name: 'What the file does' });
    await userEvent.click(within(preview).getByRole('button', { name: 'Import into the roster' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'The roster or its people changed since the file was checked, so nothing was imported. Check the file again.',
    );
    expect(screen.queryByRole('region', { name: 'What the file does' })).not.toBeInTheDocument();
    expect(applied).toBe(1);
    await waitFor(() => {
      expect(seen.filter((r) => r.path === rosterPath())).toHaveLength(2);
    });
    await userEvent.click(screen.getByRole('button', { name: 'Check the file' }));
    expect(await screen.findByRole('region', { name: 'What the file does' })).toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('offers no import of a check the roster has moved past', async () => {
    let revision = 3;
    const mine = roster().shifts[0];
    const seen = open(
      {
        [`POST ${importPath}`]: answer(() =>
          json(result({ removedCount: 1, removed: mine ? [imported(mine)] : [], kept: 1 })),
        ),
        [`POST ${rosterPath()}/shifts`]: () => {
          revision = 4;
          return json({}, 201);
        },
      },
      () => managed({ revision }),
    );
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    await check();
    const preview = await screen.findByRole('region', { name: 'What the file does' });
    expect(
      within(preview).getByRole('button', { name: 'Import into the roster' }),
    ).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: /^Ann, Tue, Nov 3, 2026/ }));
    const day = await screen.findByRole('region', { name: 'Ann · Tue, Nov 3, 2026' });
    await userEvent.click(await within(day).findByRole('button', { name: 'Add a shift' }));
    await userEvent.click(within(day).getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(seen.filter((r) => r.path === rosterPath())).toHaveLength(2);
    });
    expect(
      await within(preview).findByText(
        'The roster changed since the file was checked. Check the file again.',
      ),
    ).toBeInTheDocument();
    expect(
      within(preview).queryByRole('button', { name: 'Import into the roster' }),
    ).not.toBeInTheDocument();
  });
});
