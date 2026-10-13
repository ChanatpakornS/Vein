import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { Roster } from '../api/roster';
import { setLanguage } from '../i18n';
import { morning, nursing, units, ward } from '../test/admin';
import { apiError, json, type Reply } from '../test/fetch';
import { renderAt } from '../test/render';
import { ann, me, month, night, roster, rosterPath, shift } from '../test/roster';
import { serve, session } from '../test/session';
import { browserZone } from '../test/zone';
import { RosterScreen } from './RosterScreen';

// The fixture's month is plain data given in the URL, so no test here reads
// the clock or goes out of date.

const manager = session({
  units: [ward.id],
  grants: [{ unitId: ward.id, permissions: ['roster.view', 'roster.manage'] }],
});
const pn = nursing.ranks[0]?.id ?? '';

// manage serves Ward 5's November as a Draft its Roster Manager sees, and
// the given replies; the roster is current() at each read.
function manage(replies: Record<string, Reply>, current: () => Roster = () => draft()) {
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

function draft(overrides: Partial<Roster> = {}): Roster {
  const r = roster({ status: 'draft', canManage: true, ...overrides });
  if (!('publishedAt' in overrides)) {
    delete r.publishedAt;
  }
  return r;
}

// pick opens name's day on the grid and returns its editor.
async function pick(name: string, date: string) {
  await userEvent.click(
    await screen.findByRole('button', { name: new RegExp(`^${name}, ${date}`) }),
  );
  return screen.findByRole('region', { name: `${name} · ${date}` });
}

describe('AC-14 a Roster Manager edits single shifts', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-15 adds a shift on a person’s day, with the person’s rank as its minimum', async () => {
    const seen = manage({
      [`POST ${rosterPath()}/shifts`]: () => json({}, 201),
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const day = await pick('Ann', 'Tue, Nov 3, 2026');
    expect(within(day).getByText('No shift on this day.')).toBeInTheDocument();
    await userEvent.click(await within(day).findByRole('button', { name: 'Add a shift' }));
    expect(within(day).getByLabelText('Minimum rank')).toHaveDisplayValue(
      'The person’s own rank (RN)',
    );
    await userEvent.selectOptions(within(day).getByLabelText('Shift type'), 'ด Night');
    await userEvent.click(within(day).getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'POST',
        path: `${rosterPath()}/shifts`,
        body: { date: `${month}-03`, shiftTypeId: night.id, holderId: ann.id },
      });
    });
    await waitFor(() => {
      expect(seen.filter((r) => r.path === rosterPath())).toHaveLength(2);
    });
    await waitFor(() => {
      expect(within(day).queryByRole('button', { name: 'Save' })).not.toBeInTheDocument();
    });
  });

  it('AC-15 changes a shift’s type and minimum rank, shows the minimum, and removes one', async () => {
    const mine = draft().shifts[0];
    const seen = manage({
      [`PUT /api/v1/shifts/${mine?.id ?? ''}`]: () => json(mine),
      [`DELETE /api/v1/shifts/${mine?.id ?? ''}`]: () => new Response(null, { status: 204 }),
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const day = await pick(me.name, 'Sun, Nov 1, 2026');
    expect(
      await within(day).findByText('ด Night · 20:00–08:00 (next day) · minimum rank RN'),
    ).toBeInTheDocument();
    await userEvent.click(within(day).getByRole('button', { name: 'Change ด' }));
    expect(within(day).getByLabelText('Shift type')).toHaveDisplayValue('ด Night');
    await userEvent.selectOptions(within(day).getByLabelText('Shift type'), 'ช Morning');
    await userEvent.selectOptions(within(day).getByLabelText('Minimum rank'), 'PN');
    await userEvent.click(within(day).getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'PUT',
        path: `/api/v1/shifts/${mine?.id ?? ''}`,
        body: { date: `${month}-01`, shiftTypeId: morning.id, holderId: me.id, minRankId: pn },
      });
    });
    await userEvent.click(await within(day).findByRole('button', { name: 'Remove ด' }));
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'DELETE',
        path: `/api/v1/shifts/${mine?.id ?? ''}`,
        body: undefined,
      });
    });
  });

  it('AC-14 shows the API’s refusal of a shift in the reader’s language, and forgets it when the form reopens', async () => {
    manage({ [`POST ${rosterPath()}/shifts`]: () => apiError(409, 'shift_overlap') });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const day = await pick('Ann', 'Tue, Nov 3, 2026');
    await userEvent.click(await within(day).findByRole('button', { name: 'Add a shift' }));
    await userEvent.click(within(day).getByRole('button', { name: 'Save' }));
    expect(await within(day).findByRole('alert')).toHaveTextContent(
      'This shift overlaps another shift of the same person.',
    );
    await userEvent.click(within(day).getByRole('button', { name: 'Cancel' }));
    await userEvent.click(within(day).getByRole('button', { name: 'Add a shift' }));
    expect(within(day).queryByRole('alert')).not.toBeInTheDocument();
  });

  it('AC-14 says why no shift can be added, rather than offer a form that would fail', async () => {
    const moved = {
      ...ann,
      id: '00000000-0000-4000-8000-000000000032',
      name: 'Ben',
      member: false,
    };
    const other = { ...ann, id: '00000000-0000-4000-8000-000000000033', name: 'Cat', trackId: 'x' };
    manage({}, () => draft({ people: [...draft().people, moved, other] }));
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    let day = await pick('Ben', 'Tue, Nov 3, 2026');
    expect(await within(day).findByText(/^Ben is not a member of this unit/)).toBeInTheDocument();
    expect(within(day).queryByRole('button', { name: 'Add a shift' })).not.toBeInTheDocument();
    day = await pick('Cat', 'Tue, Nov 3, 2026');
    expect(
      await within(day).findByText(/^No shift type of this person’s track/),
    ).toBeInTheDocument();
    expect(within(day).queryByRole('button', { name: 'Add a shift' })).not.toBeInTheDocument();
  });

  it('AC-14 tells a former member’s shift it cannot keep them, but lets it go to a member', async () => {
    const moved = {
      ...ann,
      id: '00000000-0000-4000-8000-000000000032',
      name: 'Ben',
      member: false,
    };
    const held = { ...shift('00000000-0000-4000-8000-000000000053', moved.id, morning, 4) };
    const seen = manage({ [`PUT /api/v1/shifts/${held.id}`]: () => json(held) }, () =>
      draft({ people: [...draft().people, moved], shifts: [...draft().shifts, held] }),
    );
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const day = await pick('Ben', 'Wed, Nov 4, 2026');
    await userEvent.click(await within(day).findByRole('button', { name: 'Change ช' }));
    expect(within(day).getByText(/^Ben is not a member of this unit/)).toBeInTheDocument();
    expect(within(day).queryByRole('button', { name: 'Save' })).not.toBeInTheDocument();
    await userEvent.selectOptions(within(day).getByLabelText('Person'), 'Ann');
    await userEvent.click(within(day).getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'PUT',
        path: `/api/v1/shifts/${held.id}`,
        body: { date: `${month}-04`, shiftTypeId: morning.id, holderId: ann.id },
      });
    });
  });

  it('AC-14 offers a member who does not manage the roster no way to change it', async () => {
    serve({
      'GET /api/v1/org': () =>
        json({ name: 'Wattana', slug: 'wattana', defaultLanguage: 'th', timeZone: 'Asia/Bangkok' }),
      'GET /api/v1/session': () => json(session({ units: [ward.id] })),
      'GET /api/v1/units': () => json(units),
      'GET /api/v1/shift-types': () => json([morning, night]),
      [`GET ${rosterPath()}`]: () => json(roster()),
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const grid = await screen.findByRole('region', { name: 'The unit’s month' });
    expect(within(grid).queryByRole('button')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Publish' })).not.toBeInTheDocument();
  });
});

// held is a promise and the function that settles it, so a reply can wait
// until the test lets it go, whatever the speed of the render.
function held() {
  let release = () => {};
  const gate = new Promise<void>((resolve) => {
    release = resolve;
  });
  return { gate, release };
}

describe('AC-14 a Roster Manager edits single shifts, round 2', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-14 closes the Change form when its shift is removed, and puts focus back on the day', async () => {
    let current = draft();
    const mine = current.shifts[0];
    const seen = manage(
      {
        [`DELETE /api/v1/shifts/${mine?.id ?? ''}`]: () => {
          current = draft({ revision: 4, shifts: current.shifts.filter((s) => s.id !== mine?.id) });
          return new Response(null, { status: 204 });
        },
      },
      () => current,
    );
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const day = await pick(me.name, 'Sun, Nov 1, 2026');
    await userEvent.click(await within(day).findByRole('button', { name: 'Change ด' }));
    expect(within(day).getByRole('heading', { name: 'Change the shift' })).toHaveFocus();
    await userEvent.click(within(day).getByRole('button', { name: 'Remove ด' }));
    expect(await within(day).findByText('No shift on this day.')).toBeInTheDocument();
    expect(within(day).queryByRole('button', { name: 'Save' })).not.toBeInTheDocument();
    await waitFor(() => {
      expect(within(day).getByRole('button', { name: 'Add a shift' })).toHaveFocus();
    });
    expect(seen.filter((r) => r.method === 'PUT')).toHaveLength(0);
  });

  it('AC-14 puts focus on the form when it opens and back on Add when it is done', async () => {
    manage({ [`POST ${rosterPath()}/shifts`]: () => json({}, 201) });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const day = await pick('Ann', 'Tue, Nov 3, 2026');
    await userEvent.click(await within(day).findByRole('button', { name: 'Add a shift' }));
    expect(within(day).getByRole('heading', { name: 'Add a shift' })).toHaveFocus();
    await userEvent.click(within(day).getByRole('button', { name: 'Cancel' }));
    expect(within(day).getByRole('button', { name: 'Add a shift' })).toHaveFocus();
    await userEvent.click(within(day).getByRole('button', { name: 'Add a shift' }));
    await userEvent.click(within(day).getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(within(day).getByRole('button', { name: 'Add a shift' })).toHaveFocus();
    });
  });

  it('AC-14 sends a change once however often Save is pressed, and holds Remove until it is saved', async () => {
    const mine = draft().shifts[0];
    const { gate, release } = held();
    const seen = manage({
      [`PUT /api/v1/shifts/${mine?.id ?? ''}`]: async () => {
        await gate;
        return json(mine);
      },
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const day = await pick(me.name, 'Sun, Nov 1, 2026');
    await userEvent.click(await within(day).findByRole('button', { name: 'Change ด' }));
    const save = within(day).getByRole('button', { name: 'Save' });
    await userEvent.click(save);
    await userEvent.click(save);
    await waitFor(() => {
      expect(within(day).getByRole('button', { name: 'Remove ด' })).toBeDisabled();
    });
    expect(within(day).getByRole('button', { name: 'Change ด' })).toBeDisabled();
    release();
    await waitFor(() => {
      expect(within(day).queryByRole('button', { name: 'Save' })).not.toBeInTheDocument();
    });
    expect(within(day).getByRole('button', { name: 'Remove ด' })).toBeEnabled();
    expect(seen.filter((r) => r.method === 'PUT')).toHaveLength(1);
  });

  it('AC-14 removes a shift once however often Remove is pressed, and holds Save until it is gone', async () => {
    const mine = draft().shifts[0];
    const { gate, release } = held();
    const seen = manage({
      [`DELETE /api/v1/shifts/${mine?.id ?? ''}`]: async () => {
        await gate;
        return new Response(null, { status: 204 });
      },
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const day = await pick(me.name, 'Sun, Nov 1, 2026');
    await userEvent.click(await within(day).findByRole('button', { name: 'Change ด' }));
    const remove = within(day).getByRole('button', { name: 'Remove ด' });
    await userEvent.click(remove);
    await userEvent.click(remove);
    await waitFor(() => {
      expect(within(day).getByRole('button', { name: 'Save' })).toBeDisabled();
    });
    release();
    await waitFor(() => {
      expect(within(day).getByRole('button', { name: 'Remove ด' })).toBeEnabled();
    });
    expect(seen.filter((r) => r.method === 'DELETE')).toHaveLength(1);
  });

  it('AC-15 goes back from a set minimum rank to the holder’s own', async () => {
    const mine = {
      ...shift('00000000-0000-4000-8000-000000000056', me.id, night, 5),
      minRankId: pn,
    };
    const seen = manage({ [`PUT /api/v1/shifts/${mine.id}`]: () => json(mine) }, () =>
      draft({ shifts: [mine] }),
    );
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const day = await pick(me.name, 'Thu, Nov 5, 2026');
    expect(await within(day).findByText(/· minimum rank PN$/)).toBeInTheDocument();
    await userEvent.click(within(day).getByRole('button', { name: 'Change ด' }));
    expect(within(day).getByLabelText('Minimum rank')).toHaveDisplayValue('PN');
    await userEvent.selectOptions(
      within(day).getByLabelText('Minimum rank'),
      'The person’s own rank (RN)',
    );
    await userEvent.click(within(day).getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(seen).toContainEqual({
        method: 'PUT',
        path: `/api/v1/shifts/${mine.id}`,
        body: { date: `${month}-05`, shiftTypeId: night.id, holderId: me.id },
      });
    });
  });

  it('AC-15 says when a shift’s minimum rank is not of its holder’s track, rather than drop it unsaid', async () => {
    const doctors = {
      id: '00000000-0000-4000-8000-000000000013',
      name: 'Doctors',
      ranks: [{ id: '00000000-0000-4000-8000-000000000014', name: 'Resident', level: 1 }],
    };
    const mine = {
      ...shift('00000000-0000-4000-8000-000000000057', me.id, night, 5),
      minRankId: doctors.ranks[0]?.id ?? '',
    };
    manage({ 'GET /api/v1/tracks': () => json([nursing, doctors]) }, () =>
      draft({ shifts: [mine] }),
    );
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const day = await pick(me.name, 'Thu, Nov 5, 2026');
    await userEvent.click(await within(day).findByRole('button', { name: 'Change ด' }));
    expect(
      within(day).getByText(
        'This shift’s minimum rank, Resident, is not a rank of the person’s track. Saving sets the rank chosen below.',
      ),
    ).toBeInTheDocument();
    expect(within(day).getByLabelText('Minimum rank')).toHaveDisplayValue(
      'The person’s own rank (RN)',
    );
  });
});

describe('AC-14 a Roster Manager publishes a Draft', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-14 publishes it as seen; a roster changed since is refused, then published once reloaded', async () => {
    let current = draft();
    let answers = 0;
    const seen = manage(
      {
        [`POST /api/v1/rosters/${current.id ?? ''}/publish`]: () => {
          answers++;
          if (answers === 1) {
            current = draft({ revision: 4 });
            return apiError(409, 'roster_stale');
          }
          current = roster({ canManage: true, revision: 5 });
          return json({
            status: 'published',
            revision: 5,
            publishedAt: current.publishedAt,
            notified: 2,
          });
        },
      },
      () => current,
    );
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    expect(await screen.findByText(/^Draft: only Roster Managers/)).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Publish' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Someone changed this roster since you opened it. It is reloaded: check it, then publish again.',
    );
    await waitFor(() => {
      expect(screen.getByRole('button', { name: 'Publish' })).toBeEnabled();
    });
    await userEvent.click(screen.getByRole('button', { name: 'Publish' }));
    expect(await screen.findByText(/^Published Oct 20, 2026/)).toBeInTheDocument();
    expect(screen.getByText('Published: 2 members were notified.')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Publish' })).not.toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(
      seen.filter((r) => r.method === 'POST' && r.path.endsWith('/publish')).map((r) => r.body),
    ).toEqual([{ revision: 3 }, { revision: 4 }]);
  });

  it('AC-14 holds Publish while the roster reloads, and forgets a stale refusal once the roster moves on', async () => {
    let current = draft();
    let reads = 0;
    const wait = held();
    const mine = current.shifts[0];
    manage({
      [`GET ${rosterPath()}`]: async () => {
        reads++;
        if (reads > 2) {
          await wait.gate;
        }
        return json(current);
      },
      [`POST /api/v1/rosters/${current.id ?? ''}/publish`]: () => {
        current = draft({ revision: 4 });
        return apiError(409, 'roster_stale');
      },
      [`PUT /api/v1/shifts/${mine?.id ?? ''}`]: () => {
        current = draft({ revision: 5 });
        return json(mine);
      },
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    await userEvent.click(await screen.findByRole('button', { name: 'Publish' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(/^Someone changed this roster/);
    const day = await pick(me.name, 'Sun, Nov 1, 2026');
    await userEvent.click(await within(day).findByRole('button', { name: 'Change ด' }));
    await userEvent.click(within(day).getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(screen.getByRole('button', { name: 'Publish' })).toBeDisabled();
    });
    wait.release();
    await waitFor(() => {
      expect(screen.getByRole('button', { name: 'Publish' })).toBeEnabled();
    });
    expect(screen.queryByText(/^Someone changed this roster/)).not.toBeInTheDocument();
  });

  it('AC-14 shows any other refusal to publish in the reader’s language', async () => {
    setLanguage('th');
    manage({
      [`POST /api/v1/rosters/${draft().id ?? ''}/publish`]: () => apiError(403, 'forbidden'),
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    await userEvent.click(await screen.findByRole('button', { name: 'ประกาศ' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('คุณไม่มีสิทธิ์ทำรายการนี้');
  });
});

describe('AC-57 an overnight shift ends on the next day', () => {
  // The browser runs in New York, so a day boundary taken from the browser
  // instead of the hospital would be wrong.
  browserZone('America/New_York');

  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-57 marks a shift that ends on the next day at the hospital, and only that one', async () => {
    manage({}, () =>
      draft({
        shifts: [
          shift('00000000-0000-4000-8000-000000000054', me.id, night, 1),
          shift('00000000-0000-4000-8000-000000000055', me.id, morning, 3),
        ],
      }),
    );
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const items = within(await screen.findByRole('list')).getAllByRole('listitem');
    expect(items.map((li) => li.textContent)).toEqual([
      'Sun, Nov 1, 2026 · ด Night · 20:00–08:00',
      'Tue, Nov 3, 2026 · ช Morning · 08:00–16:00',
    ]);
    expect(within(items[0] as HTMLElement).getByRole('img', { name: '(next day)' })).toBeVisible();
    expect(within(items[1] as HTMLElement).queryByRole('img')).not.toBeInTheDocument();
    const day = await pick(me.name, 'Sun, Nov 1, 2026');
    expect(
      await within(day).findByText('ด Night · 20:00–08:00 (next day) · minimum rank RN'),
    ).toBeInTheDocument();
  });

  it('AC-57 marks the next day in Thai too', async () => {
    setLanguage('th');
    manage({});
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    const items = within(await screen.findByRole('list')).getAllByRole('listitem');
    expect(within(items[0] as HTMLElement).getByRole('img', { name: '(วันถัดไป)' })).toBeVisible();
    const day = await pick(me.name, 'อา. 1 พ.ย. 2569');
    expect(await within(day).findByText(/^ด Night · 20:00–08:00 \(วันถัดไป\)/)).toBeInTheDocument();
  });
});
