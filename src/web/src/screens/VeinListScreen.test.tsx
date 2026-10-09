import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { setLanguage } from '../i18n';
import { morning, units, ward } from '../test/admin';
import { json, type Reply } from '../test/fetch';
import { location, router } from '../test/navigation';
import { renderAt } from '../test/render';
import { month, night } from '../test/roster';
import { serve, session } from '../test/session';
import { annMorning, annNight, vein } from '../test/veins';
import { browserZone } from '../test/zone';
import { VeinListScreen } from './VeinListScreen';

const day = `${month}-02`;
const cat = { id: '00000000-0000-4000-8000-000000000032', name: 'Cat' };

// open serves what the vein list reads, and the given replies; requests
// records each request's path and query.
function open(replies: Record<string, Reply>) {
  const requests: string[] = [];
  const seen = serve({
    'GET /api/v1/session': () => json(session({ units: [ward.id] })),
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/shift-types': () => json([morning, night]),
    ...Object.fromEntries(
      Object.entries(replies).map(([k, reply]) => [
        k,
        (r: Request) => {
          const u = new URL(r.url);
          requests.push(u.pathname + u.search);
          return reply(r);
        },
      ]),
    ),
  });
  return { seen, requests };
}

const veins =
  (...shifts: ReturnType<typeof vein>[]) =>
  () =>
    json({ timeZone: 'Asia/Bangkok', shifts });

// rows returns the text of each row of the tab's list.
async function rows(): Promise<string[]> {
  const panel = await screen.findByRole('tabpanel');
  const list = await within(panel).findByRole('list');
  return within(list)
    .getAllByRole('listitem')
    .map((li) => li.textContent);
}

describe('AC-20 the vein list of a day', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-20 shows the person’s own shifts first, each with its type, times, status, unit and holder', async () => {
    const { requests } = open({ 'GET /api/v1/my-shifts': veins(annMorning) });
    renderAt(<VeinListScreen />, `/shifts?date=${day}`);
    expect(await rows()).toEqual(['ช08:00–16:00As rosteredWard 5 · Ann']);
    expect(screen.getByRole('tab', { name: 'Mine' })).toHaveAttribute('aria-selected', 'true');
    expect(screen.getByRole('link', { name: /08:00–16:00/ })).toHaveAttribute(
      'href',
      `/shifts/detail?id=${annMorning.id}`,
    );
    expect(requests).toEqual([`/api/v1/my-shifts?from=${day}&to=${day}`]);
    expect(screen.getByRole('heading', { name: 'Monday, November 2, 2026' })).toBeInTheDocument();
  });

  it('AC-20 shows the units’ roster of the day, a vacancy included, and keeps the tab in the URL', async () => {
    const { requests } = open({
      'GET /api/v1/my-shifts': veins(annMorning),
      'GET /api/v1/unit-shifts': veins(
        annMorning,
        vein('00000000-0000-4000-8000-000000000063', night, 2, cat),
        vein('00000000-0000-4000-8000-000000000064', night, 2, null),
      ),
    });
    renderAt(<VeinListScreen />, `/shifts?date=${day}`);
    await rows();
    await userEvent.click(screen.getByRole('tab', { name: 'My unit’s roster' }));
    await waitFor(async () => {
      expect(await rows()).toEqual([
        'ช08:00–16:00As rosteredWard 5 · Ann',
        'ด20:00–08:00As rosteredWard 5 · Cat',
        'ด20:00–08:00VacancyWard 5 · Vacancy',
      ]);
    });
    expect(location()).toBe(`/shifts?date=${day}&tab=unit`);
    expect(router.replace).toHaveBeenCalled();
    expect(router.push).not.toHaveBeenCalled();
    expect(requests).toContain(`/api/v1/unit-shifts?date=${day}`);
  });

  it('AC-20 moves to the next and the previous day', async () => {
    const { requests } = open({ 'GET /api/v1/my-shifts': veins() });
    renderAt(<VeinListScreen />, `/shifts?date=${month}-30`);
    expect(await screen.findByText('You have no shift on this day.')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Next day' }));
    expect(
      await screen.findByRole('heading', { name: 'Tuesday, December 1, 2026' }),
    ).toBeInTheDocument();
    expect(location()).toBe('/shifts?date=2026-12-01');
    await userEvent.click(screen.getByRole('button', { name: 'Previous day' }));
    await waitFor(() => {
      expect(location()).toBe(`/shifts?date=${month}-30`);
    });
    expect(requests).toContain('/api/v1/my-shifts?from=2026-12-01&to=2026-12-01');
  });

  it('AC-20 says when the units have no published shift on the day', async () => {
    open({ 'GET /api/v1/unit-shifts': veins() });
    renderAt(<VeinListScreen />, `/shifts?date=${day}&tab=unit`);
    expect(
      await screen.findByText('Your units have no published shift on this day.'),
    ).toBeInTheDocument();
  });
});

describe('AC-11 and AC-57 the day in the hospital’s calendar and zone', () => {
  browserZone('America/New_York');
  afterEach(() => {
    vi.useRealTimers();
  });

  it('AC-57 opens on today in the hospital’s zone, not the browser’s', async () => {
    // 18:00 UTC on 1 November is 2 November in Bangkok, still 1 November
    // in the browser's New York.
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date(Date.UTC(2026, 10, 1, 18)));
    const { requests } = open({ 'GET /api/v1/my-shifts': veins(annNight) });
    renderAt(<VeinListScreen />, '/shifts');
    expect(await screen.findByRole('heading', { name: /2 พฤศจิกายน/ })).toBeInTheDocument();
    expect(requests).toEqual([`/api/v1/my-shifts?from=${day}&to=${day}`]);
  });

  it('AC-57 says when the hospital’s time zone cannot be read and no day is given, instead of a blank page', async () => {
    setLanguage('en');
    const { seen } = open({
      'GET /api/v1/org': () =>
        json({ name: 'Wattana', slug: 'wattana', defaultLanguage: 'th', timeZone: 'Mars/Olympus' }),
      'GET /api/v1/my-shifts': veins(annMorning),
    });
    renderAt(<VeinListScreen />, '/shifts');
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'The hospital’s time zone, Mars/Olympus, cannot be read, so its roster cannot be shown.',
    );
    expect(screen.queryByText('Loading…')).not.toBeInTheDocument();
    expect(seen.map((r) => r.path)).not.toContain('/api/v1/my-shifts');
    expect(seen.map((r) => r.path)).not.toContain('/api/v1/unit-shifts');
  });

  it('AC-11 writes the day in Thai with its Buddhist-era year', async () => {
    open({ 'GET /api/v1/my-shifts': veins(annNight) });
    renderAt(<VeinListScreen />, `/shifts?date=${month}-03`);
    expect(
      await screen.findByRole('heading', { name: 'วันอังคารที่ 3 พฤศจิกายน พ.ศ. 2569' }),
    ).toBeInTheDocument();
    expect(await rows()).toEqual(['ด20:00–08:00ตามตารางเวรWard 5 · Ann']);
    expect(screen.getByRole('img', { name: '(วันถัดไป)' })).toBeInTheDocument();
  });
});
