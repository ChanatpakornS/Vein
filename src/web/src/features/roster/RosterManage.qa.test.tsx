import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { ShiftType } from '@/lib/api/types';
import type { Roster, RosterPerson } from '@/lib/api/types';
import { setLanguage } from '@/lib/i18n';
import en from '@/lib/i18n/en.json';
import th from '@/lib/i18n/th.json';
import { medicine, morning, nursing, root, units, ward } from '@/test/admin';
import { apiError, json, type Reply } from '@/test/fetch';
import { renderAt } from '@/test/render';
import { ann, me, month, night, roster, rosterPath, shift } from '@/test/roster';
import { serve, session } from '@/test/session';
import { RosterScreen } from './RosterScreen';

// QA acceptance tests for VEIN-049. The roster's month is plain data given
// in the URL, so nothing here reads the clock or goes out of date, and
// every wait is on what the screen shows, not on time.

const manager = session({
  units: [ward.id],
  grants: [{ unitId: ward.id, permissions: ['roster.view', 'roster.manage'] }],
});
const pn = nursing.ranks[0]?.id ?? '';
const rn = nursing.ranks[1]?.id ?? '';
const id = (n: number) => `00000000-0000-4000-8000-0000000002${String(n).padStart(2, '0')}`;
// dee holds the lower rank, PN, so her own rank differs from the others'.
const dee: RosterPerson = { ...ann, id: id(1), staffId: 'N0009', name: 'Dee', rankId: pn };

type Lang = 'en' | 'th';
const words = { en, th };

function open(
  replies: Record<string, Reply>,
  current: () => Roster = () => draft(),
  who = manager,
  types: ShiftType[] = [morning, night],
) {
  return serve({
    'GET /api/v1/org': () =>
      json({ name: 'Wattana', slug: 'wattana', defaultLanguage: 'th', timeZone: 'Asia/Bangkok' }),
    'GET /api/v1/session': () => json(who),
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/shift-types': () => json(types),
    'GET /api/v1/tracks': () => json([nursing]),
    [`GET ${rosterPath()}`]: () => json(current()),
    ...replies,
  });
}

function draft(overrides: Partial<Roster> = {}): Roster {
  const r = roster({ status: 'draft', canManage: true, ...overrides });
  if (!('publishedAt' in overrides)) {
    delete r.publishedAt;
  }
  return r;
}

// grid is the unit's month in lang.
async function grid(lang: Lang = 'en') {
  return screen.findByRole('region', { name: words[lang].roster.grid });
}

// cell is name's grid cell on day of the month.
async function cell(name: string, day: number, lang: Lang = 'en') {
  const row = within(await grid(lang))
    .getByRole('rowheader', { name })
    .closest('tr');
  if (!row) {
    throw new Error(`no row for ${name}`);
  }
  const td = row.querySelectorAll('td')[day - 1];
  if (!td) {
    throw new Error(`no day ${String(day)}`);
  }
  return td;
}

// pick opens name's day and returns its editor once the tracks are loaded.
async function pick(name: string, day: number, lang: Lang = 'en') {
  await userEvent.click(within(await cell(name, day, lang)).getByRole('button'));
  const editor = await screen.findByRole('region', { name: new RegExp(`^${name} · `) });
  await waitFor(() => {
    expect(within(editor).queryByText(words[lang].app.loading)).not.toBeInTheDocument();
  });
  return editor;
}

const rosterReads = (seen: { method: string; path: string }[]) =>
  seen.filter((r) => r.method === 'GET' && r.path === rosterPath()).length;

describe('AC-14 QA: a Roster Manager adds, changes and removes shifts', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-14 an added shift appears on the grid and in the day once the roster reloads', async () => {
    const added = shift(id(10), ann.id, night, 3);
    let current = draft();
    const seen = open(
      {
        [`POST ${rosterPath()}/shifts`]: () => {
          current = draft({ revision: 4, shifts: [...current.shifts, added] });
          return json(added, 201);
        },
      },
      () => current,
    );
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    expect(await cell('Ann', 3)).toHaveTextContent(/^$/);
    const day = await pick('Ann', 3);
    await userEvent.click(within(day).getByRole('button', { name: 'Add a shift' }));
    await userEvent.selectOptions(within(day).getByLabelText('Shift type'), 'ด Night');
    await userEvent.click(within(day).getByRole('button', { name: 'Save' }));
    expect(
      await within(day).findByText('ด Night · 20:00–08:00 (next day) · minimum rank RN'),
    ).toBeInTheDocument();
    expect(await cell('Ann', 3)).toHaveTextContent('ด');
    expect(within(await cell('Ann', 3)).getByRole('button')).toHaveAccessibleName(
      'Ann, Tue, Nov 3, 2026: ด',
    );
    expect(within(day).queryByRole('button', { name: 'Save' })).not.toBeInTheDocument();
    expect(rosterReads(seen)).toBe(2);
  });

  it('AC-14 a change moves a shift to another day and person, and the grid follows', async () => {
    const mine = shift(id(11), me.id, morning, 5);
    let current = draft({ shifts: [mine] });
    const seen = open(
      {
        [`PUT /api/v1/shifts/${mine.id}`]: () => {
          const moved = { ...shift(id(11), ann.id, morning, 6) };
          current = draft({ revision: 4, shifts: [moved] });
          return json(moved);
        },
      },
      () => current,
    );
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const day = await pick(me.name, 5);
    await userEvent.click(within(day).getByRole('button', { name: 'Change ช' }));
    expect(within(day).getByLabelText('Day')).toHaveDisplayValue('Thu, Nov 5, 2026');
    expect(within(day).getByLabelText('Person')).toHaveDisplayValue(me.name);
    await userEvent.selectOptions(within(day).getByLabelText('Day'), 'Fri, Nov 6, 2026');
    await userEvent.selectOptions(within(day).getByLabelText('Person'), 'Ann');
    await userEvent.click(within(day).getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'PUT',
        path: `/api/v1/shifts/${mine.id}`,
        body: { date: `${month}-06`, shiftTypeId: morning.id, holderId: ann.id },
      });
    });
    expect(await within(day).findByText('No shift on this day.')).toBeInTheDocument();
    await waitFor(async () => {
      expect(await cell('Ann', 6)).toHaveTextContent('ช');
    });
    expect(await cell(me.name, 5)).toHaveTextContent(/^$/);
  });

  it('AC-14 a removed shift leaves the day and the grid', async () => {
    const mine = shift(id(12), me.id, night, 7);
    let current = draft({ shifts: [mine] });
    const seen = open(
      {
        [`DELETE /api/v1/shifts/${mine.id}`]: () => {
          current = draft({ revision: 4, shifts: [] });
          return new Response(null, { status: 204 });
        },
      },
      () => current,
    );
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    expect(await cell(me.name, 7)).toHaveTextContent('ด');
    const day = await pick(me.name, 7);
    await userEvent.click(within(day).getByRole('button', { name: 'Remove ด' }));
    expect(await within(day).findByText('No shift on this day.')).toBeInTheDocument();
    expect(await cell(me.name, 7)).toHaveTextContent(/^$/);
    expect(seen.filter((r) => r.method === 'DELETE')).toHaveLength(1);
    expect(screen.queryByRole('heading', { name: 'My shifts' })).not.toBeInTheDocument();
  });
});

describe('AC-15 QA: the minimum rank defaults to the holder’s and can be overridden', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-15 a new shift for a PN offers the PN’s own rank, and an override is sent', async () => {
    const seen = open({ [`POST ${rosterPath()}/shifts`]: () => json({}, 201) }, () =>
      draft({ people: [...draft().people, dee] }),
    );
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const day = await pick('Dee', 3);
    await userEvent.click(within(day).getByRole('button', { name: 'Add a shift' }));
    expect(within(day).getByLabelText('Minimum rank')).toHaveDisplayValue(
      'The person’s own rank (PN)',
    );
    await userEvent.selectOptions(within(day).getByLabelText('Minimum rank'), 'RN');
    await userEvent.click(within(day).getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'POST',
        path: `${rosterPath()}/shifts`,
        body: { date: `${month}-03`, shiftTypeId: morning.id, holderId: dee.id, minRankId: rn },
      });
    });
  });

  it('AC-15 the default follows the person picked in the form', async () => {
    const seen = open({ [`POST ${rosterPath()}/shifts`]: () => json({}, 201) }, () =>
      draft({ people: [...draft().people, dee] }),
    );
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const day = await pick('Ann', 3);
    await userEvent.click(within(day).getByRole('button', { name: 'Add a shift' }));
    expect(within(day).getByLabelText('Minimum rank')).toHaveDisplayValue(
      'The person’s own rank (RN)',
    );
    await userEvent.selectOptions(within(day).getByLabelText('Person'), 'Dee');
    expect(within(day).getByLabelText('Minimum rank')).toHaveDisplayValue(
      'The person’s own rank (PN)',
    );
    await userEvent.click(within(day).getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'POST',
        path: `${rosterPath()}/shifts`,
        body: { date: `${month}-03`, shiftTypeId: morning.id, holderId: dee.id },
      });
    });
  });

  it('AC-15 a shift whose minimum is not its holder’s rank keeps that minimum when changed', async () => {
    const lower = { ...shift(id(13), ann.id, morning, 8), minRankId: pn };
    const seen = open({ [`PUT /api/v1/shifts/${lower.id}`]: () => json(lower) }, () =>
      draft({ shifts: [lower] }),
    );
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const day = await pick('Ann', 8);
    expect(within(day).getByText('ช Morning · 08:00–16:00 · minimum rank PN')).toBeInTheDocument();
    await userEvent.click(within(day).getByRole('button', { name: 'Change ช' }));
    expect(within(day).getByLabelText('Minimum rank')).toHaveDisplayValue('PN');
    await userEvent.selectOptions(within(day).getByLabelText('Shift type'), 'ด Night');
    await userEvent.click(within(day).getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'PUT',
        path: `/api/v1/shifts/${lower.id}`,
        body: { date: `${month}-08`, shiftTypeId: night.id, holderId: ann.id, minRankId: pn },
      });
    });
  });

  it('AC-15 a shift at its holder’s rank shows the default, and can go back to it', async () => {
    const own = shift(id(14), ann.id, morning, 9);
    const raised = { ...own, minRankId: pn };
    const seen = open({ [`PUT /api/v1/shifts/${own.id}`]: () => json(own) }, () =>
      draft({ shifts: [raised] }),
    );
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const day = await pick('Ann', 9);
    await userEvent.click(within(day).getByRole('button', { name: 'Change ช' }));
    await userEvent.selectOptions(
      within(day).getByLabelText('Minimum rank'),
      'The person’s own rank (RN)',
    );
    await userEvent.click(within(day).getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'PUT',
        path: `/api/v1/shifts/${own.id}`,
        body: { date: `${month}-09`, shiftTypeId: morning.id, holderId: ann.id },
      });
    });
  });
});

// Every refusal the API's contract lets the shift and publish calls give,
// by its HTTP status.
const saveRefusals: [number, string][] = [
  [400, 'bad_request'],
  [403, 'forbidden'],
  [404, 'not_found'],
  [409, 'shift_overlap'],
  [409, 'holder_inactive'],
  [413, 'payload_too_large'],
  [422, 'not_member'],
  [422, 'shift_type_wrong_track'],
  [422, 'shift_type_not_here'],
  [422, 'rank_not_in_track'],
  [422, 'date_invalid'],
  [422, 'month_invalid'],
  [500, 'internal'],
  [503, 'unavailable'],
];
const removeRefusals: [number, string][] = [
  [403, 'forbidden'],
  [404, 'not_found'],
  [500, 'internal'],
  [503, 'unavailable'],
];
const publishRefusals: [number, string][] = [
  [400, 'bad_request'],
  [403, 'forbidden'],
  [404, 'not_found'],
  [413, 'payload_too_large'],
  [500, 'internal'],
  [503, 'unavailable'],
];
const langs: Lang[] = ['en', 'th'];
const each = (codes: [number, string][]) =>
  langs.flatMap((lang) => codes.map(([status, code]) => ({ lang, status, code })));
const errorText = (lang: Lang, code: string) =>
  (words[lang].error as Record<string, string>)[code] ?? '';

describe('AC-14 QA: every refusal the editor can get, in the reader’s language', () => {
  it('AC-14 the error texts exist in both languages and differ', () => {
    for (const [, code] of [...saveRefusals, ...removeRefusals, ...publishRefusals]) {
      expect(errorText('en', code), code).not.toBe('');
      expect(errorText('th', code), code).not.toBe('');
      expect(errorText('th', code), code).not.toBe(errorText('en', code));
    }
  });

  it.each(each(saveRefusals))(
    'AC-14 adding a shift refused with $code ($status) reads in $lang',
    async ({ lang, status, code }) => {
      setLanguage(lang);
      const seen = open({ [`POST ${rosterPath()}/shifts`]: () => apiError(status, code) });
      renderAt(<RosterScreen />, `/roster?month=${month}`);
      const day = await pick('Ann', 3, lang);
      await userEvent.click(within(day).getByRole('button', { name: words[lang].roster.add }));
      await userEvent.click(within(day).getByRole('button', { name: words[lang].roster.save }));
      expect(await within(day).findByRole('alert')).toHaveTextContent(errorText(lang, code));
      // The roster is read again: a refusal often means it is out of date.
      await waitFor(() => {
        expect(rosterReads(seen)).toBe(2);
      });
      expect(within(day).getByRole('button', { name: words[lang].roster.save })).toBeEnabled();
    },
  );

  it.each(
    each([
      [409, 'shift_overlap'],
      [404, 'not_found'],
      [422, 'not_member'],
    ]),
  )(
    'AC-14 changing a shift refused with $code ($status) reads in $lang',
    async ({ lang, status, code }) => {
      setLanguage(lang);
      const mine = draft().shifts[0];
      open({ [`PUT /api/v1/shifts/${mine?.id ?? ''}`]: () => apiError(status, code) });
      renderAt(<RosterScreen />, `/roster?month=${month}`);
      const day = await pick(me.name, 1, lang);
      await userEvent.click(
        within(day).getByRole('button', {
          name: words[lang].roster.change.replace('{{code}}', 'ด'),
        }),
      );
      await userEvent.click(within(day).getByRole('button', { name: words[lang].roster.save }));
      expect(await within(day).findByRole('alert')).toHaveTextContent(errorText(lang, code));
    },
  );

  it.each(each(removeRefusals))(
    'AC-14 removing a shift refused with $code ($status) reads in $lang',
    async ({ lang, status, code }) => {
      setLanguage(lang);
      const mine = draft().shifts[0];
      const seen = open({
        [`DELETE /api/v1/shifts/${mine?.id ?? ''}`]: () => apiError(status, code),
      });
      renderAt(<RosterScreen />, `/roster?month=${month}`);
      const day = await pick(me.name, 1, lang);
      await userEvent.click(
        within(day).getByRole('button', {
          name: words[lang].roster.remove.replace('{{code}}', 'ด'),
        }),
      );
      expect(await within(day).findByRole('alert')).toHaveTextContent(errorText(lang, code));
      await waitFor(() => {
        expect(rosterReads(seen)).toBe(2);
      });
    },
  );

  it.each(each(publishRefusals))(
    'AC-14 publishing refused with $code ($status) reads in $lang, and the Draft stays',
    async ({ lang, status, code }) => {
      setLanguage(lang);
      const seen = open({
        [`POST /api/v1/rosters/${draft().id ?? ''}/publish`]: () => apiError(status, code),
      });
      renderAt(<RosterScreen />, `/roster?month=${month}`);
      await userEvent.click(
        await screen.findByRole('button', { name: words[lang].roster.publish }),
      );
      expect(await screen.findByRole('alert')).toHaveTextContent(errorText(lang, code));
      await waitFor(() => {
        expect(rosterReads(seen)).toBe(2);
      });
      expect(screen.getByText(words[lang].roster.draft)).toBeInTheDocument();
      expect(screen.getByRole('button', { name: words[lang].roster.publish })).toBeEnabled();
    },
  );
});

describe('AC-14 QA: a stale publish', () => {
  it.each(langs)(
    'AC-14 a publish refused as stale says so in %s, shows the change, and the retry sends the new revision',
    async (lang) => {
      setLanguage(lang);
      const theirs = shift(id(15), ann.id, night, 20);
      let current = draft();
      let tries = 0;
      const seen = open(
        {
          [`POST /api/v1/rosters/${current.id ?? ''}/publish`]: () => {
            tries++;
            if (tries === 1) {
              // Someone added a shift since the screen loaded.
              current = draft({ revision: 4, shifts: [...current.shifts, theirs] });
              return apiError(409, 'roster_stale');
            }
            current = roster({ canManage: true, revision: 5, shifts: current.shifts });
            return json({
              status: 'published',
              revision: 5,
              publishedAt: current.publishedAt,
              notified: 3,
            });
          },
        },
        () => current,
      );
      renderAt(<RosterScreen />, `/roster?month=${month}`);
      await userEvent.click(
        await screen.findByRole('button', { name: words[lang].roster.publish }),
      );
      expect(await screen.findByRole('alert')).toHaveTextContent(words[lang].roster.publishStale);
      await waitFor(async () => {
        expect(await cell('Ann', 20, lang)).toHaveTextContent('ด');
      });
      await waitFor(() => {
        expect(screen.getByRole('button', { name: words[lang].roster.publish })).toBeEnabled();
      });
      await userEvent.click(screen.getByRole('button', { name: words[lang].roster.publish }));
      expect(
        await screen.findByText(words[lang].roster.notified.replace('{{count}}', '3')),
      ).toBeInTheDocument();
      expect(
        screen.queryByRole('button', { name: words[lang].roster.publish }),
      ).not.toBeInTheDocument();
      expect(seen.filter((r) => r.path.endsWith('/publish')).map((r) => r.body)).toEqual([
        { revision: 3 },
        { revision: 4 },
      ]);
    },
  );
});

describe('AC-14 QA: a note instead of a form that cannot succeed', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  const sibling = { id: id(30), parentId: medicine.id, name: 'Ward 6', boundary: false };

  it('AC-14 a type that applies at a unit above the roster’s is offered', async () => {
    const above = { ...morning, id: id(20), code: 'บ', label: 'Evening', unitId: medicine.id };
    open({}, () => draft(), manager, [above]);
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const day = await pick('Ann', 3);
    await userEvent.click(within(day).getByRole('button', { name: 'Add a shift' }));
    expect(within(day).getByLabelText('Shift type')).toHaveDisplayValue('บ Evening');
  });

  it('AC-14 a type only of another unit, or of the root’s other track, gives the note, not a form', async () => {
    const elsewhere = { ...morning, id: id(21), code: 'บ', label: 'Evening', unitId: sibling.id };
    const otherTrack = { ...morning, id: id(22), code: 'ร', label: 'Rounds', trackId: id(40) };
    serve({
      'GET /api/v1/org': () =>
        json({ name: 'Wattana', slug: 'wattana', defaultLanguage: 'th', timeZone: 'Asia/Bangkok' }),
      'GET /api/v1/session': () => json(manager),
      'GET /api/v1/units': () => json([root, medicine, ward, sibling]),
      'GET /api/v1/shift-types': () => json([elsewhere, otherTrack]),
      'GET /api/v1/tracks': () => json([nursing]),
      [`GET ${rosterPath()}`]: () => json(draft({ shifts: [] })),
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const day = await pick('Ann', 3);
    expect(within(day).getByText(en.roster.noTypes)).toBeInTheDocument();
    expect(within(day).queryByRole('button', { name: 'Add a shift' })).not.toBeInTheDocument();
    expect(within(day).queryByRole('combobox')).not.toBeInTheDocument();
  });

  it('AC-14 the notes read in Thai', async () => {
    setLanguage('th');
    const ben = { ...ann, id: id(2), name: 'Ben', member: false };
    open({}, () => draft({ people: [...draft().people, ben] }), manager, [night]);
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    let day = await pick('Ben', 3, 'th');
    expect(
      within(day).getByText(th.roster.notMember.replace('{{name}}', 'Ben')),
    ).toBeInTheDocument();
    expect(within(day).queryByRole('button', { name: th.roster.add })).not.toBeInTheDocument();
    await userEvent.click(within(day).getByRole('button', { name: th.roster.close }));
    expect(screen.queryByRole('region', { name: /^Ben · / })).not.toBeInTheDocument();
    day = await pick('Ann', 3, 'th');
    expect(within(day).getByRole('button', { name: th.roster.add })).toBeInTheDocument();
  });

  it('AC-14 a former member is not offered as a new holder', async () => {
    const ben = { ...ann, id: id(2), name: 'Ben', member: false };
    open({}, () => draft({ people: [...draft().people, ben] }));
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const day = await pick('Ann', 3);
    await userEvent.click(within(day).getByRole('button', { name: 'Add a shift' }));
    const holders = within(within(day).getByLabelText('Person'))
      .getAllByRole('option')
      .map((o) => o.textContent);
    expect(holders).toEqual([me.name, 'Ann']);
  });
});

describe('AC-14 QA: members without roster.manage', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-14 a viewer of a Draft (roster.view only) gets no cell buttons, no Publish, no editor', async () => {
    const viewer = session({
      units: [ward.id],
      grants: [{ unitId: ward.id, permissions: ['roster.view'] }],
    });
    const seen = open({}, () => draft({ canManage: false }), viewer);
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const g = await grid();
    expect(within(g).queryByRole('button')).not.toBeInTheDocument();
    expect(await cell('Ann', 2)).toHaveTextContent('ช');
    expect(screen.queryByRole('button', { name: 'Publish' })).not.toBeInTheDocument();
    expect(screen.queryByText(en.roster.publishHint)).not.toBeInTheDocument();
    expect(seen.some((r) => r.path === '/api/v1/tracks')).toBe(false);
  });

  it('AC-14 a manager of a published roster can still edit, but has nothing to publish', async () => {
    open({}, () => roster({ canManage: true }));
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const day = await pick('Ann', 2);
    expect(within(day).getByRole('button', { name: 'Change ช' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Publish' })).not.toBeInTheDocument();
    expect(screen.queryByText(en.roster.publishHint)).not.toBeInTheDocument();
  });
});
