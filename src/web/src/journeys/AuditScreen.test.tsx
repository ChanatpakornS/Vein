import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { AuditEvent } from '@/lib/api/types';
import { setLanguage } from '@/lib/i18n';
import { units, ward } from '@/test/admin';
import { apiError, json } from '@/test/fetch';
import { location } from '@/test/navigation';
import { renderAt } from '@/test/render';
import { serve, session } from '@/test/session';
import { AuditScreen } from '@/features/audit/AuditScreen';
import { HomeScreen } from '@/features/home/HomeScreen';

const id = (n: number) => `00000000-0000-4000-8000-${String(n).padStart(12, '0')}`;

// approved is an approval with an override and its reason; expired, a
// listing Vein expired at its cutoff.
const approved: AuditEvent = {
  id: id(91),
  at: '2026-11-10T09:30:00+07:00',
  actor: { kind: 'person', name: 'Pim' },
  action: 'listing.approved',
  target: { type: 'shift', id: id(1), label: 'Ward 5 2026-11-12' },
  unitId: ward.id,
  unitName: 'Ward 5',
  before: { holder: 'Ann' },
  after: { holder: 'Cat', override: 'true', reason: 'short-staffed' },
};
const expired: AuditEvent = {
  id: id(92),
  at: '2026-11-10T08:00:00+07:00',
  actor: { kind: 'system', name: 'Vein' },
  action: 'listing.expired',
  target: { type: 'shift', id: id(2), label: 'Ward 5 2026-11-11' },
  unitId: ward.id,
  unitName: 'Ward 5',
  before: {},
  after: {},
};

const reader = session({ grants: [{ unitId: ward.id, permissions: ['audit.view'] }] });

describe('AC-50 the audit log in the browser', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-50 shows who did what, when, and what changed, an override’s reason among it', async () => {
    serve({
      'GET /api/v1/session': () => json(reader),
      'GET /api/v1/units': () => json(units),
      'GET /api/v1/audit-events': () => json({ events: [approved, expired], more: false }),
    });
    renderAt(<AuditScreen />, '/audit');
    expect(await screen.findByText('Pim')).toBeInTheDocument();
    expect(screen.getByText('listing.approved')).toBeInTheDocument();
    expect(screen.getByText('Nov 10, 2026, 09:30 · Ward 5')).toBeInTheDocument();
    expect(screen.getByText('Ann → Cat')).toBeInTheDocument();
    expect(screen.getByText('short-staffed')).toBeInTheDocument();
    expect(screen.getByText('Vein')).toBeInTheDocument();
  });

  it('AC-50 names the server operator, and a field an event cleared', async () => {
    const cleared: AuditEvent = {
      ...expired,
      id: id(93),
      actor: { kind: 'operator', name: '' },
      action: 'person.erased',
      before: { name: 'Ann' },
      after: {},
    };
    serve({
      'GET /api/v1/session': () => json(reader),
      'GET /api/v1/units': () => json(units),
      'GET /api/v1/audit-events': () => json({ events: [cleared], more: false }),
    });
    renderAt(<AuditScreen />, '/audit');
    expect(await screen.findByText('Server operator')).toBeInTheDocument();
    expect(screen.getByText('Ann →')).toBeInTheDocument();
  });

  it('AC-50 narrows to a unit, days and an action, in the URL', async () => {
    const queries: Record<string, string>[] = [];
    serve({
      'GET /api/v1/session': () => json(reader),
      'GET /api/v1/units': () => json(units),
      'GET /api/v1/audit-events': (request) => {
        queries.push(Object.fromEntries(new URL(request.url).searchParams));
        return json({ events: [], more: false });
      },
    });
    renderAt(<AuditScreen />, '/audit');
    await userEvent.selectOptions(await screen.findByLabelText('Unit'), ward.id);
    await userEvent.type(screen.getByLabelText('From'), '2026-11-01');
    await userEvent.type(screen.getByLabelText('To'), '2026-11-10');
    await userEvent.type(screen.getByLabelText('Action (such as listing)'), 'listing');
    await userEvent.click(screen.getByRole('button', { name: 'Show' }));
    await waitFor(() => {
      expect(location()).toBe(
        `/audit?unit=${ward.id}&from=2026-11-01&to=2026-11-10&action=listing`,
      );
    });
    expect(await screen.findByText('No events in this range.')).toBeInTheDocument();
    expect(queries.length).toBeGreaterThan(1);
    expect(queries[queries.length - 1]).toEqual({
      unit: ward.id,
      from: '2026-11-01',
      to: '2026-11-10',
      action: 'listing',
    });
  });

  it('AC-50 reads older events a page at a time', async () => {
    serve({
      'GET /api/v1/session': () => json(reader),
      'GET /api/v1/units': () => json(units),
      'GET /api/v1/audit-events': (request) =>
        new URL(request.url).searchParams.get('before') === expired.id
          ? json({ events: [], more: false })
          : json({ events: [approved, expired], more: true }),
    });
    renderAt(<AuditScreen />, '/audit');
    await userEvent.click(await screen.findByRole('button', { name: 'Older events' }));
    await waitFor(() => {
      expect(location()).toBe(`/audit?before=${expired.id}`);
    });
    await userEvent.click(await screen.findByRole('button', { name: 'Newest events' }));
    await waitFor(() => {
      expect(location()).toBe('/audit');
    });
    expect(await screen.findByText('Pim')).toBeInTheDocument();
  });

  it('AC-50 says why a range is refused', async () => {
    serve({
      'GET /api/v1/session': () => json(reader),
      'GET /api/v1/units': () => json(units),
      'GET /api/v1/audit-events': () => apiError(422, 'range_invalid', { maxDays: 42 }),
    });
    renderAt(<AuditScreen />, '/audit?from=2026-01-01&to=2026-03-31');
    expect(await screen.findByRole('alert')).toHaveTextContent('at most 42 days');
  });

  it('AC-50 tells someone without audit.view, and asks the API nothing', async () => {
    const seen = serve({ 'GET /api/v1/session': () => json(session()) });
    renderAt(<AuditScreen />, '/audit');
    expect(await screen.findByText('You may not read the audit log.')).toBeInTheDocument();
    expect(seen.some((r) => r.path === '/api/v1/audit-events')).toBe(false);
  });

  it('AC-50 the dashboard leads a reader to the audit log', async () => {
    serve({ 'GET /api/v1/session': () => json(reader) });
    renderAt(<HomeScreen />, '/');
    expect(await screen.findByRole('link', { name: 'Audit log' })).toHaveAttribute(
      'href',
      '/audit',
    );
  });
});

describe('AC-50 the audit log filter, errors and paging', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  // record serves the audit log, keeping the query of every request.
  function record(reply: (q: Record<string, string>) => Response | Promise<Response>) {
    const queries: Record<string, string>[] = [];
    serve({
      'GET /api/v1/session': () => json(reader),
      'GET /api/v1/units': () => json(units),
      'GET /api/v1/audit-events': (request) => {
        const q = Object.fromEntries(new URL(request.url).searchParams);
        queries.push(q);
        return reply(q);
      },
    });
    return queries;
  }

  it('AC-50 the form shows the URL’s filter again after Newest events', async () => {
    record(() => json({ events: [approved, expired], more: true }));
    renderAt(<AuditScreen />, `/audit?action=listing&before=${expired.id}`);
    const action = await screen.findByLabelText('Action (such as listing)');
    await userEvent.clear(action);
    await userEvent.type(action, 'roster');
    await userEvent.click(await screen.findByRole('button', { name: 'Newest events' }));
    await waitFor(() => {
      expect(location()).toBe('/audit?action=listing');
    });
    expect(screen.getByLabelText('Action (such as listing)')).toHaveValue('listing');
  });

  it('AC-50 a date the URL gets wrong is not sent, and the form leaves it out', async () => {
    const queries = record(() => json({ events: [approved], more: false }));
    renderAt(<AuditScreen />, '/audit?from=2026-13-45&to=2026-11-10');
    expect(await screen.findByText('Pim')).toBeInTheDocument();
    expect(queries).toEqual([{ to: '2026-11-10' }]);
    expect(screen.getByLabelText('From')).toHaveValue('');
    expect(screen.getByLabelText('To')).toHaveValue('2026-11-10');
  });

  it('AC-50 the unit applies with the days and the action on Show, from the newest events', async () => {
    const queries = record(() => json({ events: [approved], more: false }));
    renderAt(<AuditScreen />, `/audit?before=${expired.id}`);
    await userEvent.selectOptions(await screen.findByLabelText('Unit'), ward.id);
    await userEvent.type(screen.getByLabelText('From'), '2026-11-01');
    expect(location()).toBe(`/audit?before=${expired.id}`);
    expect(queries).toHaveLength(1);
    await userEvent.click(screen.getByRole('button', { name: 'Show' }));
    await waitFor(() => {
      expect(location()).toBe(`/audit?unit=${ward.id}&from=2026-11-01`);
    });
    await waitFor(() => {
      expect(queries[queries.length - 1]).toEqual({ unit: ward.id, from: '2026-11-01' });
    });
  });

  it('AC-50 a From day after the To day is refused before the API is asked', async () => {
    const queries = record(() => json({ events: [approved], more: false }));
    renderAt(<AuditScreen />, '/audit');
    await userEvent.type(await screen.findByLabelText('From'), '2026-11-10');
    await userEvent.type(screen.getByLabelText('To'), '2026-11-01');
    await userEvent.click(screen.getByRole('button', { name: 'Show' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'The From day must be on or before the To day.',
    );
    expect(location()).toBe('/audit');
    expect(queries).toEqual([{}]);
  });

  it('AC-50 a backwards range in the URL is not sent', async () => {
    const queries = record(() => json({ events: [approved], more: false }));
    renderAt(<AuditScreen />, '/audit?from=2026-11-10&to=2026-11-01');
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'The From day must be on or before the To day.',
    );
    expect(queries).toEqual([]);
  });

  it('AC-50 says when the organisation cannot be read, and still shows the events', async () => {
    serve({
      'GET /api/v1/session': () => json(reader),
      'GET /api/v1/org': () => apiError(403, 'forbidden'),
      'GET /api/v1/units': () => json(units),
      'GET /api/v1/audit-events': () => json({ events: [approved], more: false }),
    });
    renderAt(<AuditScreen />, '/audit');
    expect(await screen.findByText('Pim')).toBeInTheDocument();
    expect(
      await screen.findByText(
        'The hospital’s time zone could not be read, so times are shown as the server sent them.',
      ),
    ).toHaveAttribute('role', 'status');
    expect(screen.getByText('2026-11-10T09:30:00+07:00 · Ward 5')).toBeInTheDocument();
  });

  it('AC-50 shows every error at once', async () => {
    serve({
      'GET /api/v1/session': () => json(reader),
      'GET /api/v1/units': () => apiError(403, 'forbidden'),
      'GET /api/v1/audit-events': () => apiError(422, 'range_invalid', { maxDays: 42 }),
    });
    renderAt(<AuditScreen />, '/audit');
    await waitFor(() => {
      expect(screen.getAllByRole('alert')).toHaveLength(2);
    });
    expect(screen.getAllByRole('alert')[1]).toHaveTextContent('at most 42 days');
  });

  it('AC-50 keeps the page and the focus while older events load', async () => {
    let release = () => {};
    const later = new Promise<void>((resolve) => {
      release = resolve;
    });
    record(async (q) => {
      if (q.before === expired.id) {
        await later;
        return json({ events: [], more: false });
      }
      return json({ events: [approved, expired], more: true });
    });
    renderAt(<AuditScreen />, '/audit');
    await userEvent.click(await screen.findByRole('button', { name: 'Older events' }));
    const page = screen.getByRole('region', { name: 'Events found' });
    expect(page).toHaveFocus();
    expect(within(page).getByText('Pim')).toBeInTheDocument();
    release();
    expect(await screen.findByText('No events in this range.')).toBeInTheDocument();
    expect(page).toHaveFocus();
    await userEvent.click(screen.getByRole('button', { name: 'Newest events' }));
    expect(await screen.findByText('Pim')).toBeInTheDocument();
    expect(page).toHaveFocus();
  });

  it('AC-50 says there are no events as a status', async () => {
    record(() => json({ events: [], more: false }));
    renderAt(<AuditScreen />, '/audit');
    expect(await screen.findByText('No events in this range.')).toHaveAttribute('role', 'status');
  });

  it('AC-50 names the fields it knows in the reader’s language, and others as sent', async () => {
    setLanguage('th');
    const config: AuditEvent = { ...expired, id: id(94), before: { cutoffHours: '24' }, after: {} };
    record(() => json({ events: [approved, config], more: false }));
    renderAt(<AuditScreen />, '/audit');
    const list = await screen.findByRole('list', { name: 'เหตุการณ์' });
    expect(within(list).getByText('ผู้ถือเวร')).toBeInTheDocument();
    expect(within(list).getByText('อนุมัติแทน')).toBeInTheDocument();
    expect(within(list).getByText('เหตุผล')).toBeInTheDocument();
    expect(within(list).getByText('cutoffHours')).toBeInTheDocument();
    expect(screen.getByLabelText('การกระทำ (เช่น listing)')).toHaveAttribute(
      'placeholder',
      'listing',
    );
  });
});
