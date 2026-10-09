import { screen, within } from '@testing-library/react';
import { setLanguage } from '../i18n';
import { morning, nursing, units, ward } from '../test/admin';
import { apiError, json, type Reply } from '../test/fetch';
import { renderAt } from '../test/render';
import { ann, night } from '../test/roster';
import { serve, session } from '../test/session';
import { annMorning, annNight, detail, vein, veinPath } from '../test/veins';
import { browserZone } from '../test/zone';
import { VeinDetailScreen } from './VeinDetailScreen';

// QA acceptance tests for VEIN-057: the shift detail at /shifts/detail?id=.
// Every instant below is plain data given to the screen; nothing reads the
// clock.

function open(replies: Record<string, Reply>) {
  return serve({
    'GET /api/v1/session': () => json(session({ units: [ward.id] })),
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/tracks': () => json([nursing]),
    'GET /api/v1/shift-types': () => json([morning, night]),
    ...replies,
  });
}

function facts(): Record<string, string> {
  const out: Record<string, string> = {};
  for (const dt of screen.getAllByRole('term')) {
    out[dt.textContent] = dt.nextElementSibling?.textContent ?? '';
  }
  return out;
}

function historyEvents(): HTMLElement[] {
  const history = screen.getAllByRole('list')[0] as HTMLElement;
  return within(history)
    .getAllByRole('listitem')
    .filter((li) => li.parentElement === history);
}

describe('AC-21 QA: what the detail shows', () => {
  it('AC-21 shows every Stage 1 fact in Thai, the default language', async () => {
    open({ [`GET ${veinPath()}`]: () => json(detail()) });
    renderAt(<VeinDetailScreen />, `/shifts/detail?id=${annMorning.id}`);
    await screen.findByRole('heading', { name: 'ประวัติ' });
    const f = facts();
    expect(Object.keys(f)).toEqual([
      'หน่วยงาน',
      'วันที่',
      'ประเภทเวร',
      'เวลา',
      'สายงาน',
      'ระดับขั้นต่ำ',
      'ผู้รับเวร',
      'สถานะ',
    ]);
    expect(f['หน่วยงาน']).toBe('Wattana › Medicine › Ward 5');
    expect(f['ประเภทเวร']).toBe('ช Morning');
    expect(f['สายงาน']).toBe('Nursing');
    expect(f['ระดับขั้นต่ำ']).toBe('RN');
    expect(f['ผู้รับเวร']).toBe('Ann');
    expect(f['สถานะ']).toBe('ตามตารางเวร');
  });

  it('AC-21 asks the API for the shift the link names', async () => {
    const seen = open({ [`GET ${veinPath()}`]: () => json(detail()) });
    renderAt(<VeinDetailScreen />, `/shifts/detail?id=${annMorning.id}`);
    await screen.findByRole('heading', { name: 'ประวัติ' });
    expect(seen.map((r) => r.path)).toContain(veinPath(annMorning.id));
  });

  it('AC-21 shows a traded shift as traded', async () => {
    open({ [`GET ${veinPath()}`]: () => json(detail({ status: 'traded' })) });
    setLanguage('en');
    renderAt(<VeinDetailScreen />, `/shifts/detail?id=${annMorning.id}`);
    await screen.findByRole('heading', { name: 'History' });
    expect(facts()['Status']).toBe('Traded');
  });

  it('AC-21 a published shift does not say Draft', async () => {
    open({ [`GET ${veinPath()}`]: () => json(detail()) });
    setLanguage('en');
    renderAt(<VeinDetailScreen />, `/shifts/detail?id=${annMorning.id}`);
    await screen.findByRole('heading', { name: 'History' });
    expect(facts()['Status']).not.toContain('Draft');
  });

  it('AC-21 shows the type colour as an SVG fill, with no inline style', async () => {
    open({ [`GET ${veinPath()}`]: () => json(detail()) });
    const { container } = renderAt(<VeinDetailScreen />, `/shifts/detail?id=${annMorning.id}`);
    await screen.findByRole('heading', { name: 'ประวัติ' });
    const rect = container.querySelector('dd svg rect');
    expect(rect?.getAttribute('fill')).toBe(morning.colour);
    expect(container.querySelector('[style]')).toBeNull();
  });

  it('AC-21 shows a type it does not know as ?', async () => {
    const unknown = vein(
      annMorning.id,
      { ...morning, id: '00000000-0000-4000-8000-0000000000ff' },
      2,
    );
    open({ [`GET ${veinPath()}`]: () => json(detail({}, unknown)) });
    setLanguage('en');
    renderAt(<VeinDetailScreen />, `/shifts/detail?id=${annMorning.id}`);
    await screen.findByRole('heading', { name: 'History' });
    expect(facts()['Type']?.trim()).toBe('?');
  });

  it('AC-21 history names who did an action it does not know, and a holder change', async () => {
    open({
      [`GET ${veinPath()}`]: () =>
        json(
          detail({
            history: [
              {
                at: '2026-10-21T09:00:00+07:00',
                action: 'shift.something',
                actor: 'Rosa',
                changes: [{ field: 'holder', from: 'Ann', to: 'Bee' }],
              },
            ],
          }),
        ),
    });
    setLanguage('en');
    renderAt(<VeinDetailScreen />, `/shifts/detail?id=${annMorning.id}`);
    await screen.findByRole('heading', { name: 'History' });
    const events = historyEvents();
    expect(events).toHaveLength(1);
    expect(events[0]).toHaveTextContent('Rosa changed this shift');
    expect(events[0]).toHaveTextContent('Holder: Ann → Bee');
  });

  it('AC-21 a link with no id at all says not found and asks nothing', async () => {
    const seen = open({});
    renderAt(<VeinDetailScreen />, '/shifts/detail');
    expect(await screen.findByRole('alert')).toHaveTextContent('ไม่พบเวรนี้');
    expect(seen.some((r) => r.path.startsWith('/api/v1/shifts/'))).toBe(false);
  });

  it('AC-21 a 404 shows no facts of the shift', async () => {
    open({ [`GET ${veinPath()}`]: () => apiError(404, 'not_found') });
    renderAt(<VeinDetailScreen />, `/shifts/detail?id=${annMorning.id}`);
    expect(await screen.findByRole('alert')).toHaveTextContent('ไม่พบเวรนี้');
    expect(screen.queryByRole('term')).not.toBeInTheDocument();
    expect(screen.queryByText('Ann')).not.toBeInTheDocument();
  });

  // A 5xx is retried three times with backoff (about 7 s) before it shows.
  it('AC-21 a server failure is not reported as not found', { timeout: 20_000 }, async () => {
    open({ [`GET ${veinPath()}`]: () => apiError(500, 'internal') });
    setLanguage('en');
    renderAt(<VeinDetailScreen />, `/shifts/detail?id=${annMorning.id}`);
    const alert = await screen.findByRole('alert', {}, { timeout: 15_000 });
    expect(alert).not.toHaveTextContent('This shift does not exist');
    expect(screen.queryByRole('term')).not.toBeInTheDocument();
  });
});

describe('AC-11 QA: Thai dates in the history', () => {
  it('AC-11 history times and changed dates use Buddhist-era years in Thai', async () => {
    open({ [`GET ${veinPath()}`]: () => json(detail()) });
    renderAt(<VeinDetailScreen />, `/shifts/detail?id=${annMorning.id}`);
    await screen.findByRole('heading', { name: 'ประวัติ' });
    const events = historyEvents();
    for (const li of events) {
      expect(li.firstChild?.textContent).toContain('2569');
      expect(li.firstChild?.textContent).not.toContain('2026');
    }
    expect(events[1]).toHaveTextContent('Rosa แก้ไขเวรนี้');
    const change = within(events[1] as HTMLElement).getByRole('listitem').textContent;
    expect(change).toMatch(/^วันที่: .*2569 → .*2569$/);
    expect(change).not.toContain('2026');
  });

  it('AC-11 English is offered and shows Gregorian years', async () => {
    open({ [`GET ${veinPath()}`]: () => json(detail()) });
    setLanguage('en');
    renderAt(<VeinDetailScreen />, `/shifts/detail?id=${annMorning.id}`);
    await screen.findByRole('heading', { name: 'History' });
    expect(facts()['Date']).toContain('2026');
    expect(facts()['Date']).not.toContain('2569');
  });
});

describe('AC-57 QA: the browser ahead of Bangkok', () => {
  browserZone('Pacific/Auckland');

  it('AC-57 a night shift crossing midnight shows Bangkok times and the next-day mark', async () => {
    open({ [`GET ${veinPath(annNight.id)}`]: () => json(detail({}, annNight)) });
    renderAt(<VeinDetailScreen />, `/shifts/detail?id=${annNight.id}`);
    await screen.findByRole('heading', { name: 'ประวัติ' });
    expect(facts()['เวลา']).toBe('20:00–08:00');
    expect(screen.getByRole('img', { name: '(วันถัดไป)' })).toBeInTheDocument();
    expect(facts()['วันที่']).toContain('3');
  });

  it('AC-57 a history event late in the Bangkok evening keeps its Bangkok date and time', async () => {
    open({
      [`GET ${veinPath()}`]: () =>
        json(
          detail({
            history: [
              {
                at: '2026-10-20T23:30:00+07:00',
                action: 'roster.published',
                actor: 'Rosa',
                changes: [],
              },
            ],
          }),
        ),
    });
    setLanguage('en');
    renderAt(<VeinDetailScreen />, `/shifts/detail?id=${annMorning.id}`);
    await screen.findByRole('heading', { name: 'History' });
    expect(historyEvents()[0]?.firstChild?.textContent).toBe('Oct 20, 2026, 23:30');
  });

  it('AC-57 a day shift does not get the next-day mark', async () => {
    open({ [`GET ${veinPath()}`]: () => json(detail()) });
    renderAt(<VeinDetailScreen />, `/shifts/detail?id=${annMorning.id}`);
    await screen.findByRole('heading', { name: 'ประวัติ' });
    expect(screen.queryByRole('img', { name: '(วันถัดไป)' })).not.toBeInTheDocument();
  });
});

describe('AC-57 QA: the browser behind Bangkok', () => {
  browserZone('America/Los_Angeles');

  it('AC-57 an early-morning Bangkok shift keeps its Bangkok date and times', async () => {
    const early = vein(annMorning.id, { ...morning, start: '06:00', lengthMinutes: 480 }, 2, ann);
    open({ [`GET ${veinPath()}`]: () => json(detail({ history: [] }, early)) });
    setLanguage('en');
    renderAt(<VeinDetailScreen />, `/shifts/detail?id=${annMorning.id}`);
    await screen.findByRole('heading', { name: 'History' });
    expect(facts()['Date']).toBe(`Mon, Nov 2, 2026`);
    expect(facts()['Times']).toBe('06:00–14:00');
    expect(screen.queryByRole('img', { name: '(next day)' })).not.toBeInTheDocument();
  });
});

describe('AC-57 QA: the organisation’s zone, not a fixed one', () => {
  browserZone('UTC');

  it('AC-57 shows times in the zone the API gives for the organisation', async () => {
    // The same instants as annMorning (08:00–16:00 in Bangkok) read 10:00–18:00 in Tokyo.
    open({ [`GET ${veinPath()}`]: () => json(detail({ timeZone: 'Asia/Tokyo', history: [] })) });
    setLanguage('en');
    renderAt(<VeinDetailScreen />, `/shifts/detail?id=${annMorning.id}`);
    await screen.findByRole('heading', { name: 'History' });
    expect(facts()['Times']).toBe('10:00–18:00');
  });

  it('AC-57 a zone it cannot read is said, not replaced by the browser’s', async () => {
    open({ [`GET ${veinPath()}`]: () => json(detail({ timeZone: 'Mars/Olympus' })) });
    setLanguage('en');
    renderAt(<VeinDetailScreen />, `/shifts/detail?id=${annMorning.id}`);
    expect(await screen.findByRole('alert')).toHaveTextContent('Mars/Olympus');
    expect(screen.queryByRole('term')).not.toBeInTheDocument();
  });
});
