import { act, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { PersonDetail } from '@/lib/api/types';
import { setLanguage } from '@/lib/i18n';
import { nursing, units, ward } from '@/test/admin';
import { json } from '@/test/fetch';
import { renderAt } from '@/test/render';
import { serve } from '@/test/session';
import { PeopleScreen } from './PeopleScreen';

const somchai: PersonDetail = {
  id: '00000000-0000-4000-8000-000000000030',
  staffId: 'N001',
  name: 'Somchai',
  trackId: nursing.id,
  rankId: nursing.ranks[0]?.id ?? '',
  homeUnitId: ward.id,
  secondaryUnitIds: [],
  active: true,
  erased: false,
};
const malee: PersonDetail = {
  ...somchai,
  id: '00000000-0000-4000-8000-000000000031',
  staffId: 'N002',
  name: 'Malee',
};
const mana: PersonDetail = {
  ...somchai,
  id: '00000000-0000-4000-8000-000000000032',
  staffId: 'N003',
  name: 'Mana',
};

// pending is a reply the test answers when it chooses.
function pending() {
  let answer: (r: Response) => void = () => undefined;
  const reply = new Promise<Response>((resolve) => {
    answer = resolve;
  });
  return { reply, answer };
}

// people serves GET /people with reply, given the query's parameters, and
// returns each request's query.
function people(reply: (q: URLSearchParams) => Response | Promise<Response>) {
  const asked: URLSearchParams[] = [];
  serve({
    'GET /api/v1/people': (r) => {
      const q = new URL(r.url).searchParams;
      asked.push(q);
      return reply(q);
    },
    'GET /api/v1/tracks': () => json([nursing]),
    'GET /api/v1/units': () => json(units),
  });
  return asked;
}

const searchbox = () => screen.getByRole('searchbox');

async function find(text: string) {
  await userEvent.clear(searchbox());
  if (text !== '') {
    await userEvent.type(searchbox(), text);
  }
  await userEvent.click(screen.getByRole('button', { name: 'Find' }));
}

describe('AC-73 searching and paging People (QA)', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-73/keeps the last results on screen while a new search loads', async () => {
    const later = pending();
    people((q) => (q.get('q') === 'ma' ? later.reply : json({ people: [somchai] })));
    renderAt(<PeopleScreen />, '/admin/people');
    await screen.findByRole('cell', { name: 'N001' });
    await find('ma');
    // The search is asked, and Somchai stays until its answer comes.
    expect(screen.getByRole('cell', { name: 'N001' })).toBeInTheDocument();
    expect(screen.queryByText('Loading…')).not.toBeInTheDocument();
    expect(screen.queryByText('No people yet. Import a staff list to add them.')).toBeNull();
    later.answer(json({ people: [malee, mana] }));
    expect(await screen.findByRole('cell', { name: 'N002' })).toBeInTheDocument();
    expect(screen.getByRole('cell', { name: 'N003' })).toBeInTheDocument();
    expect(screen.queryByRole('cell', { name: 'N001' })).not.toBeInTheDocument();
  });

  it('AC-73/Show more reads the next page of the search, not of everyone', async () => {
    const asked = people((q) => {
      if (q.get('q') !== 'ma') return json({ people: [somchai], next: 'all-1' });
      return q.get('after') === 'ma-1'
        ? json({ people: [mana] })
        : json({ people: [malee], next: 'ma-1' });
    });
    renderAt(<PeopleScreen />, '/admin/people');
    await screen.findByRole('cell', { name: 'N001' });
    await find('ma');
    await screen.findByRole('cell', { name: 'N002' });
    await userEvent.click(screen.getByRole('button', { name: 'Show more' }));
    expect(await screen.findByRole('cell', { name: 'N003' })).toBeInTheDocument();
    expect(screen.getByRole('cell', { name: 'N002' })).toBeInTheDocument();
    expect(screen.queryByRole('cell', { name: 'N001' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Show more' })).not.toBeInTheDocument();
    const last = asked.at(-1);
    expect(last?.get('q')).toBe('ma');
    expect(last?.get('after')).toBe('ma-1');
  });

  it('AC-73/sends the search trimmed, with % and Thai as typed, and an empty one lists everyone', async () => {
    const asked = people((q) => json({ people: q.get('q') === null ? [somchai, malee] : [malee] }));
    renderAt(<PeopleScreen />, '/admin/people');
    await screen.findByRole('cell', { name: 'N001' });
    await find('  100% มา_ ');
    await waitFor(() => {
      expect(screen.queryByRole('cell', { name: 'N001' })).not.toBeInTheDocument();
    });
    expect(asked.at(-1)?.get('q')).toBe('100% มา_');
    await find('');
    expect(await screen.findByRole('cell', { name: 'N001' })).toBeInTheDocument();
    expect(asked.every((q) => q.get('q') !== '')).toBe(true);
    expect(asked[0]?.toString()).toBe('');
  });

  it('AC-73/shows no Show more on the last page', async () => {
    people(() => json({ people: [somchai, malee] }));
    renderAt(<PeopleScreen />, '/admin/people');
    await screen.findByRole('cell', { name: 'N002' });
    expect(screen.queryByRole('button', { name: 'Show more' })).not.toBeInTheDocument();
  });

  it('AC-73/says the search, Find and Show more in Thai', async () => {
    people((q) =>
      q.get('after') ? json({ people: [malee] }) : json({ people: [somchai], next: 'c' }),
    );
    renderAt(<PeopleScreen />, '/admin/people');
    await screen.findByRole('cell', { name: 'N001' });
    act(() => {
      setLanguage('th');
    });
    expect(
      await screen.findByRole('searchbox', { name: 'ค้นหาด้วยชื่อหรือรหัสพนักงาน' }),
    ).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'ค้นหา' })).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'แสดงเพิ่ม' }));
    expect(await screen.findByRole('cell', { name: 'N002' })).toBeInTheDocument();
  });

  it('AC-73/Show more cannot add a page of the last search while a new one loads', async () => {
    const later = pending();
    const asked = people((q) => {
      if (q.get('q') === 'ma') return later.reply;
      return q.get('after') ? json({ people: [mana] }) : json({ people: [somchai], next: 'all-1' });
    });
    renderAt(<PeopleScreen />, '/admin/people');
    await screen.findByRole('cell', { name: 'N001' });
    expect(screen.getByRole('button', { name: 'Show more' })).toBeEnabled();
    await find('ma');
    await waitFor(() => {
      expect(asked.some((q) => q.get('q') === 'ma')).toBe(true);
    });
    // Somchai's page stays on screen while 'ma' loads, but it offers no Show more.
    expect(screen.getByRole('cell', { name: 'N001' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Show more' })).not.toBeInTheDocument();
    expect(asked.filter((q) => q.get('after') !== null)).toHaveLength(0);
    act(() => {
      later.answer(json({ people: [malee] }));
    });
    expect(await screen.findByRole('cell', { name: 'N002' })).toBeInTheDocument();
    expect(screen.queryByRole('cell', { name: 'N001' })).not.toBeInTheDocument();
    expect(screen.queryByRole('cell', { name: 'N003' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Show more' })).not.toBeInTheDocument();
    expect(asked.filter((q) => q.get('after') !== null)).toHaveLength(0);
  });

  it('AC-73/Show more cannot add a stale page while two loaded pages reload after a switch-off', async () => {
    const all = ['N001', 'N002', 'N003', 'N004', 'N005'].map((staffId, i) => ({
      ...somchai,
      id: `00000000-0000-4000-8000-00000000005${String(i)}`,
      staffId,
      name: `Person ${staffId}`,
    }));
    let held = all;
    let armed = false;
    let release = () => {};
    const gate = new Promise<void>((r) => {
      release = r;
    });
    const asked: string[] = [];
    const replies: Parameters<typeof serve>[0] = {
      'GET /api/v1/people': async (r) => {
        const after = new URL(r.url).searchParams.get('after') ?? '';
        asked.push(after);
        if (after === '' && armed) await gate;
        const rest = held.filter((p) => p.staffId > after);
        const page = rest.slice(0, 2);
        const last = page.at(-1);
        return json(
          rest.length > 2 && last ? { people: page, next: last.staffId } : { people: page },
        );
      },
      'GET /api/v1/tracks': () => json([nursing]),
      'GET /api/v1/units': () => json(units),
    };
    for (const p of all) {
      replies[`PUT /api/v1/people/${p.id}/active`] = async (r) => {
        const body = (await r.json()) as { active: boolean };
        held = held.map((x) => (x.id === p.id ? { ...x, active: body.active } : x));
        return json(held.find((x) => x.id === p.id));
      };
    }
    serve(replies);
    const ids = () =>
      screen
        .getAllByRole('row')
        .slice(1)
        .map((r) => within(r).queryAllByRole('cell')[0]?.textContent ?? '')
        .filter((t) => /^N00\d$/.test(t));
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.click(await screen.findByRole('button', { name: 'Show more' }));
    await screen.findByRole('cell', { name: 'N004' });
    expect(asked).toEqual(['', 'N002']);
    armed = true;
    await userEvent.click(screen.getByRole('button', { name: 'Switch off Person N003' }));
    await waitFor(() => {
      expect(asked).toEqual(['', 'N002', '']);
    });
    await waitFor(() => {
      expect(screen.getByRole('button', { name: 'Show more' })).toBeDisabled();
    });
    await userEvent.click(screen.getByRole('button', { name: 'Show more' }));
    expect(asked).toEqual(['', 'N002', '']);
    act(() => {
      release();
    });
    await waitFor(() => {
      expect(screen.getByRole('button', { name: 'Show more' })).toBeEnabled();
    });
    // The refetch read the two loaded pages again, and nothing past them.
    expect(asked).toEqual(['', 'N002', '', 'N002']);
    expect(ids()).toEqual(['N001', 'N002', 'N003', 'N004']);
    await userEvent.click(screen.getByRole('button', { name: 'Show more' }));
    await screen.findByRole('cell', { name: 'N005' });
    expect(ids()).toEqual(['N001', 'N002', 'N003', 'N004', 'N005']);
    expect(asked).toEqual(['', 'N002', '', 'N002', 'N004']);
  });
});
