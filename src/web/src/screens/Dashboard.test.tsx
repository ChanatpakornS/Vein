import { screen, within } from '@testing-library/react';
import { setLanguage } from '../i18n';
import { morning, units, ward } from '../test/admin';
import { apiError, json, type Reply } from '../test/fetch';
import { renderAt } from '../test/render';
import { month, night } from '../test/roster';
import { serve, session } from '../test/session';
import { annMorning, annNight } from '../test/veins';
import { browserZone } from '../test/zone';
import { HomeScreen } from './HomeScreen';

// open serves the dashboard with shifts as the person's own, changed by
// replies; requests records each request for them, with its query.
function open(shifts: (typeof annMorning)[], replies: Record<string, Reply> = {}) {
  const requests: string[] = [];
  serve({
    'GET /api/v1/session': () => json(session({ units: [ward.id] })),
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/shift-types': () => json([morning, night]),
    'GET /api/v1/my-shifts': (r) => {
      const u = new URL(r.url);
      requests.push(u.pathname + u.search);
      return json({ timeZone: 'Asia/Bangkok', shifts });
    },
    ...replies,
  });
  return requests;
}

// nextWeek returns the dashboard's list of the next seven days.
async function nextWeek(name: string): Promise<HTMLElement> {
  return screen.findByRole('region', { name });
}

describe('AC-18 the dashboard’s next seven days', () => {
  // The browser is in New York; the hospital is in Bangkok.
  browserZone('America/New_York');
  beforeEach(() => {
    // 18:00 UTC on 1 November is 2 November in Bangkok.
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date(Date.UTC(2026, 10, 1, 18)));
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it('AC-18 lists the person’s shifts from today to six days on, in the hospital’s zone', async () => {
    setLanguage('en');
    const requests = open([annMorning, annNight]);
    renderAt(<HomeScreen />, '/');
    const region = await nextWeek('Your next 7 days');
    const rows = await within(region).findAllByRole('listitem');
    expect(rows.map((li) => li.textContent)).toEqual([
      'Mon, Nov 2, 2026ช08:00–16:00As rosteredWard 5 · Ann',
      'Tue, Nov 3, 2026ด20:00–08:00As rosteredWard 5 · Ann',
    ]);
    expect(within(rows[0] as HTMLElement).getByRole('link')).toHaveAttribute(
      'href',
      `/shifts/detail?id=${annMorning.id}`,
    );
    expect(requests).toEqual([`/api/v1/my-shifts?from=${month}-02&to=${month}-08`]);
    expect(within(region).getByRole('link', { name: 'My calendar' })).toHaveAttribute(
      'href',
      '/calendar',
    );
  });

  it('AC-18 says when the person has no shift in the next seven days', async () => {
    setLanguage('en');
    open([]);
    renderAt(<HomeScreen />, '/');
    expect(
      await within(await nextWeek('Your next 7 days')).findByText(
        'You have no shift in the next 7 days.',
      ),
    ).toBeInTheDocument();
  });

  it('AC-18 says when the hospital’s time zone cannot be read, instead of a blank list', async () => {
    setLanguage('en');
    const requests = open([annMorning], {
      'GET /api/v1/org': () =>
        json({ name: 'Wattana', slug: 'wattana', defaultLanguage: 'th', timeZone: 'Mars/Olympus' }),
    });
    renderAt(<HomeScreen />, '/');
    const region = await nextWeek('Your next 7 days');
    expect(await within(region).findByRole('alert')).toHaveTextContent(
      'The hospital’s time zone, Mars/Olympus, cannot be read, so its roster cannot be shown.',
    );
    expect(within(region).queryByText('Loading…')).not.toBeInTheDocument();
    expect(within(region).queryByRole('list')).not.toBeInTheDocument();
    expect(within(region).getByRole('link', { name: 'My calendar' })).toHaveAttribute(
      'href',
      '/calendar',
    );
    expect(requests).toEqual([]);
  });

  it('AC-18 says when the hospital cannot be loaded, instead of a blank list', async () => {
    setLanguage('en');
    const requests = open([annMorning], {
      'GET /api/v1/org': () => apiError(400, 'bad_request'),
    });
    renderAt(<HomeScreen />, '/');
    const region = await nextWeek('Your next 7 days');
    expect(await within(region).findByText('The request was not valid.')).toBeInTheDocument();
    expect(within(region).queryByRole('list')).not.toBeInTheDocument();
    expect(requests).toEqual([]);
  });

  it('AC-11 writes the dates in Thai with Buddhist-era years', async () => {
    open([annMorning]);
    renderAt(<HomeScreen />, '/');
    const region = await nextWeek('เวร 7 วันข้างหน้า');
    expect(await within(region).findByText('จ. 2 พ.ย. 2569')).toBeInTheDocument();
    expect(within(region).getByText('ตามตารางเวร')).toBeInTheDocument();
  });
});
