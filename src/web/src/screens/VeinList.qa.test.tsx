import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { setLanguage } from '../i18n';
import { morning, nursing, units, ward } from '../test/admin';
import { apiError, json, type Reply } from '../test/fetch';
import { location, router } from '../test/navigation';
import { renderAt } from '../test/render';
import { month, night } from '../test/roster';
import { serve, session } from '../test/session';
import { annMorning, annNight, detail, vein, veinPath } from '../test/veins';
import { browserZone } from '../test/zone';
import { VeinDetailScreen } from './VeinDetailScreen';
import { VeinListScreen } from './VeinListScreen';

// QA acceptance tests for VEIN-058: the vein list at /shifts?date=&tab=.
// Every date is plain data; the tests that need "now" fake Date alone, at a
// fixed instant.

const day = `${month}-02`;
const bob = { id: '00000000-0000-4000-8000-000000000033', name: 'Bob' };

// open serves what the vein list reads, with the organisation in timeZone;
// requests records each listing request's path and query.
function open(replies: Record<string, Reply>, timeZone = 'Asia/Bangkok') {
  const requests: string[] = [];
  serve({
    'GET /api/v1/org': () =>
      json({ name: 'Wattana', slug: 'wattana', defaultLanguage: 'th', timeZone }),
    'GET /api/v1/session': () => json(session({ units: [ward.id] })),
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/tracks': () => json([nursing]),
    'GET /api/v1/shift-types': () => json([morning, night]),
    ...Object.fromEntries(
      Object.entries(replies).map(([k, reply]) => [
        k,
        (r: Request) => {
          const u = new URL(r.url);
          if (u.pathname.endsWith('-shifts')) {
            requests.push(u.pathname + u.search);
          }
          return reply(r);
        },
      ]),
    ),
  });
  return requests;
}

const veins =
  (shifts: ReturnType<typeof vein>[], timeZone = 'Asia/Bangkok') =>
  () =>
    json({ timeZone, shifts });

async function rows(): Promise<string[]> {
  const panel = await screen.findByRole('tabpanel');
  const list = await within(panel).findByRole('list');
  return within(list)
    .getAllByRole('listitem')
    .map((li) => li.textContent);
}

describe('AC-20 QA: the day and the tab in the URL', () => {
  browserZone('America/New_York');
  afterEach(() => {
    vi.useRealTimers();
  });

  it.each(['2026-02-30', 'tomorrow', '2026-11-2', '1999-12-31'])(
    'AC-20 an invalid date (%s) falls back to today in the organisation’s zone',
    async (bad) => {
      // 18:00 UTC on 1 November is 2 November in Bangkok, 1 November in New York.
      vi.useFakeTimers({ toFake: ['Date'] });
      vi.setSystemTime(new Date(Date.UTC(2026, 10, 1, 18)));
      setLanguage('en');
      const requests = open({ 'GET /api/v1/my-shifts': veins([annMorning]) });
      renderAt(<VeinListScreen />, `/shifts?date=${bad}`);
      expect(
        await screen.findByRole('heading', { name: 'Monday, November 2, 2026' }),
      ).toBeInTheDocument();
      expect(await rows()).toEqual(['ช08:00–16:00As rosteredWard 5 · Ann']);
      expect(requests).toEqual([`/api/v1/my-shifts?from=${day}&to=${day}`]);
    },
  );

  it('AC-20 an unknown tab falls back to Mine and asks for no unit roster', async () => {
    setLanguage('en');
    const requests = open({
      'GET /api/v1/my-shifts': veins([annMorning]),
      'GET /api/v1/unit-shifts': veins([annMorning]),
    });
    renderAt(<VeinListScreen />, `/shifts?date=${day}&tab=open`);
    expect(await rows()).toEqual(['ช08:00–16:00As rosteredWard 5 · Ann']);
    expect(screen.getByRole('tab', { name: 'Mine' })).toHaveAttribute('aria-selected', 'true');
    expect(screen.getByRole('tab', { name: 'My unit’s roster' })).toHaveAttribute(
      'aria-selected',
      'false',
    );
    expect(screen.getAllByRole('tab')).toHaveLength(2); // no Open for me in Stage 1
    expect(requests).toEqual([`/api/v1/my-shifts?from=${day}&to=${day}`]);
  });

  it('AC-20 keeps the tab while moving days, and going back to Mine drops it from the URL', async () => {
    setLanguage('en');
    const requests = open({
      'GET /api/v1/my-shifts': veins([]),
      'GET /api/v1/unit-shifts': veins([]),
    });
    renderAt(<VeinListScreen />, `/shifts?date=${day}&tab=unit`);
    expect(
      await screen.findByText('Your units have no published shift on this day.'),
    ).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Previous day' }));
    await waitFor(() => {
      expect(location()).toBe(`/shifts?date=${month}-01&tab=unit`);
    });
    expect(
      await screen.findByRole('heading', { name: 'Sunday, November 1, 2026' }),
    ).toBeInTheDocument();
    await waitFor(() => {
      expect(requests).toContain(`/api/v1/unit-shifts?date=${month}-01`);
    });
    await userEvent.click(screen.getByRole('tab', { name: 'Mine' }));
    await waitFor(() => {
      expect(location()).toBe(`/shifts?date=${month}-01`);
    });
    expect(await screen.findByText('You have no shift on this day.')).toBeInTheDocument();
    expect(router.push).not.toHaveBeenCalled();
    expect(router.replace).toHaveBeenCalled();
  });

  it('AC-20 cannot move before the first day the API takes', async () => {
    setLanguage('en');
    open({ 'GET /api/v1/my-shifts': veins([]) });
    renderAt(<VeinListScreen />, '/shifts?date=2000-01-01');
    expect(await screen.findByText('You have no shift on this day.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Previous day' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Next day' })).toBeEnabled();
  });
});

describe('AC-20 QA: what each row shows', () => {
  it('AC-20 shows a traded shift with its present holder, and a vacancy, each linking to its detail', async () => {
    setLanguage('en');
    const traded = vein('00000000-0000-4000-8000-000000000071', morning, 2, bob, {
      status: 'traded',
    });
    const vacancy = vein('00000000-0000-4000-8000-000000000072', night, 2, null);
    open({ 'GET /api/v1/unit-shifts': veins([traded, vacancy]) });
    renderAt(<VeinListScreen />, `/shifts?date=${day}&tab=unit`);
    expect(await rows()).toEqual([
      'ช08:00–16:00TradedWard 5 · Bob',
      'ด20:00–08:00VacancyWard 5 · Vacancy',
    ]);
    const links = within(screen.getByRole('tabpanel')).getAllByRole('link');
    expect(links.map((a) => a.getAttribute('href'))).toEqual([
      `/shifts/detail?id=${traded.id}`,
      `/shifts/detail?id=${vacancy.id}`,
    ]);
  });

  it('AC-20 says when the unit roster cannot be read, rather than showing an empty day', async () => {
    setLanguage('en');
    open({ 'GET /api/v1/unit-shifts': () => apiError(422, 'date_invalid') });
    renderAt(<VeinListScreen />, `/shifts?date=${day}&tab=unit`);
    expect(await screen.findByRole('alert')).toBeInTheDocument();
    expect(
      screen.queryByText('Your units have no published shift on this day.'),
    ).not.toBeInTheDocument();
  });

  it('AC-20 the detail of a night shift links back to the day it starts on', async () => {
    setLanguage('en');
    open({ [`GET ${veinPath(annNight.id)}`]: () => json(detail({}, annNight)) });
    renderAt(<VeinDetailScreen />, `/shifts/detail?id=${annNight.id}`);
    expect(await screen.findByRole('link', { name: 'All shifts of this day' })).toHaveAttribute(
      'href',
      `/shifts?date=${month}-03`,
    );
  });
});

describe('AC-11 QA: the list in Thai, the default language', () => {
  it('AC-11 names the tabs, the days, a vacancy and the empty day in Thai with a Buddhist-era year', async () => {
    const vacancy = vein('00000000-0000-4000-8000-000000000072', night, 2, null);
    open({
      'GET /api/v1/my-shifts': veins([]),
      'GET /api/v1/unit-shifts': veins([vacancy]),
    });
    renderAt(<VeinListScreen />, `/shifts?date=${day}`);
    expect(await screen.findByText('วันนี้คุณไม่มีเวร')).toBeInTheDocument();
    expect(
      screen.getByRole('heading', { name: 'วันจันทร์ที่ 2 พฤศจิกายน พ.ศ. 2569' }),
    ).toBeInTheDocument();
    expect(screen.getAllByRole('tab').map((t) => t.textContent)).toEqual([
      'ของฉัน',
      'ตารางเวรหน่วยของฉัน',
    ]);
    expect(screen.getByRole('button', { name: 'วันก่อน' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'วันถัดไป' })).toBeInTheDocument();
    await userEvent.click(screen.getByRole('tab', { name: 'ตารางเวรหน่วยของฉัน' }));
    expect(await rows()).toEqual(['ด20:00–08:00เวรว่างWard 5 · เวรว่าง']);
  });
});

describe('AC-57 QA: the organisation’s zone, not Bangkok’s nor the browser’s', () => {
  browserZone('America/New_York');
  afterEach(() => {
    vi.useRealTimers();
  });

  it('AC-57 takes today in an organisation zone other than Bangkok', async () => {
    // 11:00 UTC on 1 November is already 2 November at UTC+14 (Kiritimati),
    // still 1 November in Bangkok and in New York.
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date(Date.UTC(2026, 10, 1, 11)));
    setLanguage('en');
    const requests = open(
      { 'GET /api/v1/my-shifts': veins([annMorning], 'Pacific/Kiritimati') },
      'Pacific/Kiritimati',
    );
    renderAt(<VeinListScreen />, '/shifts');
    expect(
      await screen.findByRole('heading', { name: 'Monday, November 2, 2026' }),
    ).toBeInTheDocument();
    expect(requests).toEqual([`/api/v1/my-shifts?from=${day}&to=${day}`]);
    // 08:00 in Bangkok is 15:00 at UTC+14, and a 16:00 end is 23:00.
    expect(await rows()).toEqual(['ช15:00–23:00As rosteredWard 5 · Ann']);
  });

  it('AC-57 shows a night crossing midnight on its start day, with its end the next day', async () => {
    setLanguage('en');
    open({ 'GET /api/v1/unit-shifts': veins([annNight]) });
    renderAt(<VeinListScreen />, `/shifts?date=${month}-03&tab=unit`);
    expect(await rows()).toEqual(['ด20:00–08:00As rosteredWard 5 · Ann']);
    expect(screen.getByRole('img', { name: '(next day)' })).toBeInTheDocument();
  });
});
