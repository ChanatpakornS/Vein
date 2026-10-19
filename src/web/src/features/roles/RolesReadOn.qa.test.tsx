import { act, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { PersonDetail } from '@/lib/api/types';
import { setLanguage } from '@/lib/i18n';
import { nursing, units, ward } from '@/test/admin';
import { apiError, json, type Reply } from '@/test/fetch';
import { renderAt } from '@/test/render';
import { serve } from '@/test/session';
import { RolesScreen } from './RolesScreen';

// Round 3: the Roles person picker's read-on past pages with no active
// person, probed with slow pages, many pages, a search changed while it
// reads on, an unmount while it reads on, and a failed page: each page is
// asked for once, and nothing is asked for after an active person, the
// last page, a failed page, a new search or an unmount.

const active: PersonDetail = {
  id: '00000000-0000-4000-8000-000000000060',
  staffId: 'N900',
  name: 'Somchai',
  trackId: nursing.id,
  rankId: nursing.ranks[0]?.id ?? '',
  homeUnitId: ward.id,
  secondaryUnitIds: [],
  active: true,
  erased: false,
};
const malee: PersonDetail = {
  ...active,
  id: '00000000-0000-4000-8000-000000000061',
  staffId: 'N901',
  name: 'Malee',
};
// inactive is the inactive person on page i.
const inactive = (i: number): PersonDetail => ({
  ...active,
  id: `00000000-0000-4000-8000-0000000001${String(i).padStart(2, '0')}`,
  staffId: `N${String(i).padStart(3, '0')}`,
  name: `Gone ${String(i)}`,
  active: false,
});
const roles = [{ role: { builtin: 'staff' }, permissions: ['roster.view'] }];

// api serves the Roles screen with people answering GET /people; asked
// holds each people request's q and after.
function api(people: Reply) {
  const asked: { q: string | null; after: string | null }[] = [];
  serve({
    'GET /api/v1/roles': () => json(roles),
    'GET /api/v1/role-assignments': () => json({ assignments: [] }),
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/people': (r) => {
      const p = new URL(r.url).searchParams;
      asked.push({ q: p.get('q'), after: p.get('after') });
      return people(r);
    },
  });
  return asked;
}

const wait = (ms: number) => new Promise((r) => setTimeout(r, ms));
// settle lets ms pass in short acts, so React renders, and runs effects,
// as replies come in, as it does outside a test.
const settle = async (ms = 400) => {
  for (let t = 0; t < ms; t += 20) {
    await act(async () => {
      await wait(20);
    });
  }
};
const findBox = () => screen.getByLabelText('Find a person by name or staff ID');
// pageNo is the page an after cursor asks for: null is page 0, 'cN' page N.
const pageNo = (after: string | null) => (after === null ? 0 : Number(after.slice(1)));
// cursors is the after of pages 0 to n-1.
const cursors = (q: string, n: number) =>
  Array.from({ length: n }, (_, i) => ({ q, after: i === 0 ? null : `c${String(i)}` }));

describe('AC-73 the Roles picker reads on, round 3 (QA)', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-73/slow pages: reads on through each page once, then stops at the active person', async () => {
    const asked = api(async (r) => {
      const p = new URL(r.url).searchParams;
      if (p.get('q') === null) return json({ people: [malee] });
      const n = pageNo(p.get('after'));
      await wait(30);
      // Page 5 has the active person, and a page still follows.
      return n === 5
        ? json({ people: [active], next: 'c6' })
        : json({ people: [inactive(n)], next: `c${String(n + 1)}` });
    });
    renderAt(<RolesScreen />, '/admin/roles');
    await screen.findByRole('option', { name: 'N901 Malee' });
    await userEvent.type(findBox(), 'n');
    expect(
      await screen.findByRole('option', { name: 'N900 Somchai' }, { timeout: 3000 }),
    ).toBeInTheDocument();
    await settle(500);
    expect(asked.filter((a) => a.q === 'n')).toEqual(cursors('n', 6));
    expect(screen.queryByText('Loading…')).not.toBeInTheDocument();
  });

  it('AC-73/many pages with no active person: reads to the last page once each, says no one matches, and reads no further', async () => {
    const last = 24;
    const asked = api((r) => {
      const p = new URL(r.url).searchParams;
      if (p.get('q') === null) return json({ people: [malee] });
      const n = pageNo(p.get('after'));
      return n === last
        ? json({ people: [inactive(n)] })
        : json({ people: [inactive(n)], next: `c${String(n + 1)}` });
    });
    renderAt(<RolesScreen />, '/admin/roles');
    await screen.findByRole('option', { name: 'N901 Malee' });
    await userEvent.type(findBox(), 'gone');
    expect(
      await screen.findByText(
        'No active person’s name or staff ID contains “gone”.',
        {},
        { timeout: 3000 },
      ),
    ).toBeInTheDocument();
    await settle(500);
    expect(asked.filter((a) => a.q === 'gone')).toEqual(cursors('gone', last + 1));
    expect(screen.queryByText('Loading…')).not.toBeInTheDocument();
  });

  it('AC-73/a search changed while reading on reads no more of the old search, and answers the new one', async () => {
    let release = () => {};
    const held = new Promise<void>((r) => {
      release = r;
    });
    const asked = api(async (r) => {
      const p = new URL(r.url).searchParams;
      const q = p.get('q');
      if (q === null) return json({ people: [malee] });
      if (q === 'no') return json({ people: [active] });
      const n = pageNo(p.get('after'));
      if (n === 2) await held;
      return json({ people: [inactive(n)], next: `c${String(n + 1)}` });
    });
    renderAt(<RolesScreen />, '/admin/roles');
    await screen.findByRole('option', { name: 'N901 Malee' });
    await userEvent.type(findBox(), 'n');
    await settle();
    // Page 2 of 'n' is held; the search changes under it.
    expect(asked.filter((a) => a.q === 'n')).toEqual(cursors('n', 3));
    await userEvent.type(findBox(), 'o');
    expect(await screen.findByRole('option', { name: 'N900 Somchai' })).toBeInTheDocument();
    release();
    await settle(500);
    expect(asked.filter((a) => a.q === 'n')).toEqual(cursors('n', 3));
    expect(asked.filter((a) => a.q === 'no')).toEqual([{ q: 'no', after: null }]);
    expect(screen.getByRole('option', { name: 'N900 Somchai' })).toBeInTheDocument();
    expect(screen.queryByRole('option', { name: /Gone/ })).not.toBeInTheDocument();
    expect(screen.queryByText('Loading…')).not.toBeInTheDocument();
  });

  it('AC-73/an unmount while reading on asks for no further page', async () => {
    let release = () => {};
    const held = new Promise<void>((r) => {
      release = r;
    });
    const asked = api(async (r) => {
      const p = new URL(r.url).searchParams;
      if (p.get('q') === null) return json({ people: [malee] });
      const n = pageNo(p.get('after'));
      if (n === 1) await held;
      return json({ people: [inactive(n)], next: `c${String(n + 1)}` });
    });
    const { unmount } = renderAt(<RolesScreen />, '/admin/roles');
    await screen.findByRole('option', { name: 'N901 Malee' });
    await userEvent.type(findBox(), 'n');
    await settle();
    expect(asked.filter((a) => a.q === 'n')).toEqual(cursors('n', 2));
    unmount();
    release();
    await settle(500);
    expect(asked.filter((a) => a.q === 'n')).toEqual(cursors('n', 2));
  });

  it('AC-73/a slow page that fails while reading on stops the read-on, keeps the find box, and asks again for nothing', async () => {
    const asked = api(async (r) => {
      const p = new URL(r.url).searchParams;
      const q = p.get('q');
      if (q === null) return json({ people: [malee] });
      if (q === 'som') return json({ people: [active] });
      const n = pageNo(p.get('after'));
      await wait(30);
      if (n === 3) return apiError(400, 'bad_request');
      return json({ people: [inactive(n)], next: `c${String(n + 1)}` });
    });
    renderAt(<RolesScreen />, '/admin/roles');
    await screen.findByRole('option', { name: 'N901 Malee' });
    await userEvent.type(findBox(), 'n');
    expect(await screen.findByRole('alert', {}, { timeout: 3000 })).toBeInTheDocument();
    await settle(500);
    expect(asked.filter((a) => a.q === 'n')).toEqual(cursors('n', 4));
    expect(screen.queryByText(/No active person/)).not.toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Import people first' })).not.toBeInTheDocument();
    expect(screen.queryByText('Loading…')).not.toBeInTheDocument();
    // The find box stays, and a new search is answered.
    await userEvent.clear(findBox());
    await userEvent.type(findBox(), 'som');
    expect(await screen.findByRole('option', { name: 'N900 Somchai' })).toBeInTheDocument();
  });

  it('AC-73/with no search, many pages with no active person read to the last and then say to import people', async () => {
    const last = 8;
    const asked = api(async (r) => {
      const n = pageNo(new URL(r.url).searchParams.get('after'));
      await wait(10);
      return n === last
        ? json({ people: [inactive(n)] })
        : json({ people: [inactive(n)], next: `c${String(n + 1)}` });
    });
    renderAt(<RolesScreen />, '/admin/roles');
    expect(
      await screen.findByRole('link', { name: 'Import people first' }, { timeout: 3000 }),
    ).toBeInTheDocument();
    await settle(500);
    expect(asked).toEqual(
      Array.from({ length: last + 1 }, (_, i) => ({
        q: null,
        after: i === 0 ? null : `c${String(i)}`,
      })),
    );
  });
});
