import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { AuditEvent } from '@/lib/api/types';
import { setLanguage } from '@/lib/i18n';
import { units, ward } from '@/test/admin';
import { json } from '@/test/fetch';
import { location } from '@/test/navigation';
import { renderAt } from '@/test/render';
import { serve, session } from '@/test/session';
import { AuditScreen } from './AuditScreen';

// QA acceptance tests for AC-50 on the browser audit screen, covering what
// the developer's tests leave unproven: the order the events are shown in,
// the target, a person's name as it was, a filter opened from the URL, and
// the next page's events.

const id = (n: number) => `00000000-0000-4000-8000-${String(n).padStart(12, '0')}`;

const newer: AuditEvent = {
  id: id(201),
  at: '2026-11-10T10:00:00+07:00',
  actor: { kind: 'person', name: 'Pim Old-Surname' },
  action: 'roster.changed',
  target: { type: 'shift', id: id(11), label: 'Ward 5 2026-11-14 morning' },
  unitId: ward.id,
  unitName: 'Ward 5',
  before: { holder: 'Ann' },
  after: { holder: 'Bee' },
};
const older: AuditEvent = {
  id: id(202),
  at: '2026-11-09T07:15:00+07:00',
  actor: { kind: 'person', name: 'Dao' },
  action: 'config.changed',
  target: { type: 'unit', id: ward.id, label: 'Ward 5 cutoff' },
  unitId: ward.id,
  unitName: 'Ward 5',
  before: { cutoffHours: '24' },
  after: { cutoffHours: '48' },
};
const oldest: AuditEvent = {
  id: id(203),
  at: '2026-11-01T06:00:00+07:00',
  actor: { kind: 'person', name: 'Eve' },
  action: 'listing.created',
  target: { type: 'shift', id: id(12), label: 'Ward 5 2026-11-05 night' },
  unitId: ward.id,
  unitName: 'Ward 5',
  before: {},
  after: { status: 'open' },
};

// The reader's own name today differs from the name an event carries, so a
// shown name can only have come from the event.
const reader = session({
  person: { id: id(300), staffId: 'A0300', name: 'Pim New-Surname' },
  grants: [{ unitId: ward.id, permissions: ['audit.view'] }],
});

describe('AC-50 QA acceptance: the audit screen', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-50/shows events in the order the API gives, newest first, each with its target', async () => {
    serve({
      'GET /api/v1/session': () => json(reader),
      'GET /api/v1/units': () => json(units),
      'GET /api/v1/audit-events': () => json({ events: [newer, older], more: false }),
    });
    renderAt(<AuditScreen />, '/audit');
    const list = await screen.findByRole('list', { name: 'Events' });
    const items = within(list).getAllByRole('listitem');
    expect(items).toHaveLength(2);
    expect(items[0]).toHaveTextContent('Nov 10, 2026, 10:00 · Ward 5');
    expect(items[0]).toHaveTextContent('roster.changed');
    expect(items[0]).toHaveTextContent('Ward 5 2026-11-14 morning');
    expect(items[0]).toHaveTextContent('Ann → Bee');
    expect(items[1]).toHaveTextContent('Nov 9, 2026, 07:15 · Ward 5');
    expect(items[1]).toHaveTextContent('config.changed');
    expect(items[1]).toHaveTextContent('Ward 5 cutoff');
    expect(items[1]).toHaveTextContent('cutoffHours');
    expect(items[1]).toHaveTextContent('24 → 48');
  });

  it('AC-50/a person is named as they were when they acted, not as now', async () => {
    serve({
      'GET /api/v1/session': () => json(reader),
      'GET /api/v1/units': () => json(units),
      'GET /api/v1/audit-events': () => json({ events: [newer], more: false }),
    });
    renderAt(<AuditScreen />, '/audit');
    expect(await screen.findByText('Pim Old-Surname')).toBeInTheDocument();
    expect(screen.queryByText('Pim New-Surname')).not.toBeInTheDocument();
  });

  it('AC-50/a field the event set shows its new value', async () => {
    serve({
      'GET /api/v1/session': () => json(reader),
      'GET /api/v1/units': () => json(units),
      'GET /api/v1/audit-events': () => json({ events: [oldest], more: false }),
    });
    renderAt(<AuditScreen />, '/audit');
    const list = await screen.findByRole('list', { name: 'Events' });
    expect(within(list).getByText('status')).toBeInTheDocument();
    expect(within(list).getByText('open')).toBeInTheDocument();
  });

  it('AC-50/a filter opened from the URL asks the API for it and fills the form', async () => {
    const queries: Record<string, string>[] = [];
    serve({
      'GET /api/v1/session': () => json(reader),
      'GET /api/v1/units': () => json(units),
      'GET /api/v1/audit-events': (request) => {
        queries.push(Object.fromEntries(new URL(request.url).searchParams));
        return json({ events: [older], more: false });
      },
    });
    renderAt(<AuditScreen />, `/audit?unit=${ward.id}&from=2026-11-01&to=2026-11-10&action=config`);
    expect(await screen.findByText('Dao')).toBeInTheDocument();
    expect(queries[0]).toEqual({
      unit: ward.id,
      from: '2026-11-01',
      to: '2026-11-10',
      action: 'config',
    });
    expect(await screen.findByLabelText('Unit')).toHaveValue(ward.id);
    expect(screen.getByLabelText('From')).toHaveValue('2026-11-01');
    expect(screen.getByLabelText('To')).toHaveValue('2026-11-10');
    expect(screen.getByLabelText('Action (such as listing)')).toHaveValue('config');
  });

  it('AC-50/Older events asks for the page before the last event, keeps the filter, and shows it', async () => {
    const queries: Record<string, string>[] = [];
    serve({
      'GET /api/v1/session': () => json(reader),
      'GET /api/v1/units': () => json(units),
      'GET /api/v1/audit-events': (request) => {
        const q = Object.fromEntries(new URL(request.url).searchParams);
        queries.push(q);
        return q.before === older.id
          ? json({ events: [oldest], more: false })
          : json({ events: [newer, older], more: true });
      },
    });
    renderAt(<AuditScreen />, '/audit?action=listing');
    await userEvent.click(await screen.findByRole('button', { name: 'Older events' }));
    await waitFor(() => {
      expect(location()).toBe(`/audit?action=listing&before=${older.id}`);
    });
    expect(await screen.findByText('Eve')).toBeInTheDocument();
    expect(screen.queryByText('Dao')).not.toBeInTheDocument();
    expect(queries[queries.length - 1]).toEqual({ action: 'listing', before: older.id });
    // The last page offers no older events.
    expect(screen.queryByRole('button', { name: 'Older events' })).not.toBeInTheDocument();
  });

  it('AC-50/changing the filter starts again from the newest events', async () => {
    serve({
      'GET /api/v1/session': () => json(reader),
      'GET /api/v1/units': () => json(units),
      'GET /api/v1/audit-events': () => json({ events: [oldest], more: false }),
    });
    renderAt(<AuditScreen />, `/audit?before=${older.id}`);
    await userEvent.type(await screen.findByLabelText('Action (such as listing)'), 'listing');
    await userEvent.click(screen.getByRole('button', { name: 'Show' }));
    await waitFor(() => {
      expect(location()).toBe('/audit?action=listing');
    });
  });

  it('AC-50/without audit.view in any unit, a grant of something else does not open the log', async () => {
    const seen = serve({
      'GET /api/v1/session': () =>
        json(session({ grants: [{ unitId: ward.id, permissions: ['trade.approve'] }] })),
    });
    renderAt(<AuditScreen />, `/audit?unit=${ward.id}`);
    expect(await screen.findByText('You may not read the audit log.')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Show' })).not.toBeInTheDocument();
    expect(seen.some((r) => r.path === '/api/v1/audit-events')).toBe(false);
  });
});
