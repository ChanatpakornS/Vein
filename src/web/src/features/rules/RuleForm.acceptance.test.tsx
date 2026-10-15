import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { Track } from '@/lib/api/types';
import type { Rule, RuleSettings } from '@/lib/api/types';
import { setLanguage } from '@/lib/i18n';
import { medicine, nursing, root, units, ward } from '@/test/admin';
import { apiError, json, type Reply } from '@/test/fetch';
import { renderAt } from '@/test/render';
import { defaultRules } from '@/test/rules';
import { serve } from '@/test/session';
import { RulesScreen } from './RulesScreen';

// QA acceptance tests for VEIN-080 (AC-43 in the browser): the boundaries
// the developer's tests leave open.

const settings = { tradeCutoffHours: 24, defaultLanguage: 'th', line: { connected: false } };
const doctors: Track = { id: '00000000-0000-4000-8000-000000000030', name: 'Doctors', ranks: [] };
const at = (rule: string, unitId: string = ward.id) =>
  `/api/v1/rules/${nursing.id}/${unitId}/${rule}`;

function rulesAt(unitId: string, change: (r: Rule) => Rule = (r) => r): RuleSettings {
  const b = defaultRules(unitId);
  return { ...b, rules: b.rules.map(change) };
}

async function open(
  current: () => RuleSettings,
  replies: Record<string, Reply> = {},
  opts: { unitId?: string; tracks?: Track[] } = {},
) {
  const unitId = opts.unitId ?? ward.id;
  const seen = serve({
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/tracks': () => json(opts.tracks ?? [nursing]),
    'GET /api/v1/settings': () => json(settings),
    'GET /api/v1/rules': () => json(current()),
    ...replies,
  });
  renderAt(<RulesScreen />, `/admin/rules?unit=${unitId}`);
  await screen.findByRole('rowheader', { name: 'Minimum rest between shifts' });
  return seen;
}

function writes(seen: { method: string; path: string; body: unknown }[]) {
  return seen.filter((r) => r.method !== 'GET');
}

async function change(name: string) {
  await userEvent.click(screen.getByRole('button', { name: `Change ${name}` }));
}

async function setNumber(label: string, value: string) {
  await userEvent.clear(screen.getByLabelText(label));
  await userEvent.type(screen.getByLabelText(label), value);
}

describe('AC-43 QA: change, lock and clear rules in the browser', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-43/a rule the unit itself locked can still be changed there, and unlocked', async () => {
    const seen = await open(
      () =>
        rulesAt(ward.id, (r) =>
          r.rule === 'duty'
            ? {
                ...r,
                limit: 600,
                from: ward.id,
                locked: true,
                own: { severity: 'block', limit: 600, locked: true },
              }
            : r,
        ),
      { [`PUT ${at('duty')}`]: () => json(rulesAt(ward.id)) },
    );
    await change('Maximum continuous duty');
    const lock = screen.getByLabelText('Lock it: the units below cannot change it');
    expect(lock).toBeChecked();
    expect(screen.getByRole('button', { name: 'Use the value from above' })).toBeInTheDocument();
    await userEvent.click(lock);
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(writes(seen)).toEqual([
        { method: 'PUT', path: at('duty'), body: { severity: 'block', limit: 600, locked: false } },
      ]);
    });
  });

  it('AC-43/at the root, a rule the root locked can be changed', async () => {
    await open(
      () =>
        rulesAt(root.id, (r) =>
          r.rule === 'rest'
            ? {
                ...r,
                from: root.id,
                locked: true,
                own: { severity: 'block', limit: 660, locked: true },
              }
            : r,
        ),
      {},
      { unitId: root.id },
    );
    expect(
      screen.getByRole('button', { name: 'Change Minimum rest between shifts' }),
    ).toBeInTheDocument();
  });

  it("AC-43/a value inherited from a unit above, unlocked, starts the form and is saved as the unit's own", async () => {
    const seen = await open(
      () =>
        rulesAt(ward.id, (r) =>
          r.rule === 'rest' ? { ...r, limit: 599, from: medicine.id, locked: false } : r,
        ),
      { [`PUT ${at('rest')}`]: () => json(rulesAt(ward.id)) },
    );
    await change('Minimum rest between shifts');
    expect(screen.getByLabelText('Hours')).toHaveValue(9);
    expect(screen.getByLabelText('Minutes')).toHaveValue(59);
    expect(screen.getByLabelText('Lock it: the units below cannot change it')).not.toBeChecked();
    expect(
      screen.queryByRole('button', { name: 'Use the value from above' }),
    ).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(writes(seen)).toEqual([
        { method: 'PUT', path: at('rest'), body: { severity: 'block', limit: 599, locked: false } },
      ]);
    });
  });

  it('AC-43/the 7-day maximum is set to the minute, up to 168 hours', async () => {
    const seen = await open(() => rulesAt(ward.id), {
      [`PUT ${at('week')}`]: () => json(rulesAt(ward.id)),
    });
    await change('Maximum hours in any 7 days');
    expect(screen.getByLabelText('Hours')).toHaveAttribute('max', '168');
    expect(screen.getByLabelText('Minutes')).toHaveAttribute('max', '59');
    await setNumber('Hours', '167');
    await setNumber('Minutes', '59');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(writes(seen)).toEqual([
        {
          method: 'PUT',
          path: at('week'),
          body: { severity: 'override', limit: 10079, locked: false },
        },
      ]);
    });
  });

  it('AC-43/rest and duty take at most 48 hours in the hours field', async () => {
    await open(() => rulesAt(ward.id));
    await change('Minimum rest between shifts');
    expect(screen.getByLabelText('Hours')).toHaveAttribute('max', '48');
    await userEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    await change('Maximum continuous duty');
    expect(screen.getByLabelText('Hours')).toHaveAttribute('max', '48');
  });

  it('AC-43/a trade quota of 0, which forbids trading, is sent as 0', async () => {
    const seen = await open(() => rulesAt(ward.id), {
      [`PUT ${at('trade_quota')}`]: () => json(rulesAt(ward.id)),
    });
    await change('Monthly trade quota');
    const count = screen.getByLabelText('Trades a month, at most');
    expect(count).toHaveAttribute('min', '0');
    expect(count).toHaveAttribute('max', '100');
    await setNumber('Trades a month, at most', '0');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(writes(seen)).toEqual([
        {
          method: 'PUT',
          path: at('trade_quota'),
          body: { severity: 'override', limit: 0, locked: false },
        },
      ]);
    });
  });

  it('AC-43/days in a row are bounded 1 to 31', async () => {
    await open(() => rulesAt(ward.id));
    await change('Maximum consecutive working days');
    const count = screen.getByLabelText('Days in a row, at most');
    expect(count).toHaveAttribute('min', '1');
    expect(count).toHaveAttribute('max', '31');
  });

  it('AC-43/the shift-type quota takes at most 10 lines', async () => {
    const nine = Array.from({ length: 9 }, (_, i) => ({ codes: ['ช'], max: i }));
    const seen = await open(
      () => rulesAt(ward.id, (r) => (r.rule === 'type_quota' ? { ...r, quotas: nine } : r)),
      { [`PUT ${at('type_quota')}`]: () => json(rulesAt(ward.id)) },
    );
    await change('Monthly quota per shift type');
    const add = screen.getByRole('button', { name: 'Add a line' });
    expect(add).toBeEnabled();
    await userEvent.click(add);
    expect(screen.getByLabelText('Shift codes, joined with +, line 10')).toBeInTheDocument();
    expect(add).toBeDisabled();
    await userEvent.type(screen.getByLabelText('Shift codes, joined with +, line 10'), 'ด');
    await setNumber('Days a month, line 10', '31');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(writes(seen)).toHaveLength(1);
    });
    const body = writes(seen)[0]?.body as { quotas: unknown[] };
    expect(body.quotas).toHaveLength(10);
    expect(body.quotas[9]).toEqual({ codes: ['ด'], max: 31 });
  });

  it('AC-43/removing a quota line leaves it out, and codes are trimmed', async () => {
    const seen = await open(
      () =>
        rulesAt(ward.id, (r) =>
          r.rule === 'type_quota'
            ? {
                ...r,
                quotas: [
                  { codes: ['ช', 'บ'], max: 2 },
                  { codes: ['ด'], max: 8 },
                ],
              }
            : r,
        ),
      { [`PUT ${at('type_quota')}`]: () => json(rulesAt(ward.id)) },
    );
    await change('Monthly quota per shift type');
    await userEvent.click(screen.getByRole('button', { name: 'Remove line 1' }));
    await userEvent.clear(screen.getByLabelText('Shift codes, joined with +, line 1'));
    await userEvent.type(screen.getByLabelText('Shift codes, joined with +, line 1'), 'ด + บ');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(writes(seen)).toEqual([
        {
          method: 'PUT',
          path: at('type_quota'),
          body: { severity: 'override', quotas: [{ codes: ['ด', 'บ'], max: 8 }], locked: false },
        },
      ]);
    });
  });

  it('AC-43/a toggle that is on is turned off and locked', async () => {
    const seen = await open(() => rulesAt(ward.id), {
      [`PUT ${at('on_top')}`]: () => json(rulesAt(ward.id)),
    });
    await change('On-top field visible');
    expect(screen.getByLabelText('On')).toBeChecked();
    await userEvent.click(screen.getByLabelText('On'));
    await userEvent.click(screen.getByLabelText('Lock it: the units below cannot change it'));
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(writes(seen)).toEqual([
        { method: 'PUT', path: at('on_top'), body: { on: false, locked: true } },
      ]);
    });
  });

  it('AC-43/a toggle a unit above locked offers no change', async () => {
    await open(() =>
      rulesAt(ward.id, (r) =>
        r.rule === 'reason' ? { ...r, on: true, from: root.id, locked: true } : r,
      ),
    );
    expect(
      screen.queryByRole('button', { name: 'Change Reason required on release' }),
    ).not.toBeInTheDocument();
  });

  it('AC-43/a limit out of range is refused with its text, and the form stays open', async () => {
    await open(() => rulesAt(ward.id), {
      [`PUT ${at('rest')}`]: () => apiError(422, 'rule_limit_invalid'),
    });
    await change('Minimum rest between shifts');
    await setNumber('Hours', '0');
    await setNumber('Minutes', '0');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      "This value is outside the rule's range.",
    );
    expect(
      screen.getByRole('heading', { name: 'Change: Minimum rest between shifts' }),
    ).toBeInTheDocument();
  });

  it('AC-43/a refused clear is shown, and the form stays open', async () => {
    await open(
      () =>
        rulesAt(ward.id, (r) =>
          r.rule === 'days'
            ? { ...r, limit: 5, from: ward.id, own: { severity: 'block', limit: 5, locked: false } }
            : r,
        ),
      { [`DELETE ${at('days')}`]: () => apiError(403, 'forbidden') },
    );
    await change('Maximum consecutive working days');
    await userEvent.click(screen.getByRole('button', { name: 'Use the value from above' }));
    expect(await screen.findByRole('alert')).not.toBeEmptyDOMElement();
    expect(screen.getByRole('button', { name: 'Save' })).toBeInTheDocument();
  });

  it('AC-43/cancel sends nothing', async () => {
    const seen = await open(() => rulesAt(ward.id));
    await change('Minimum rest between shifts');
    await setNumber('Hours', '9');
    await userEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(screen.queryByRole('heading', { name: /^Change:/ })).not.toBeInTheDocument();
    expect(writes(seen)).toEqual([]);
  });

  it('AC-43/changing the track closes the form', async () => {
    await open(() => rulesAt(ward.id), {}, { tracks: [nursing, doctors] });
    await change('Minimum rest between shifts');
    expect(screen.getByRole('heading', { name: /^Change:/ })).toBeInTheDocument();
    await userEvent.selectOptions(screen.getByLabelText('Track'), doctors.id);
    await waitFor(() => {
      expect(screen.queryByRole('heading', { name: /^Change:/ })).not.toBeInTheDocument();
    });
  });
});
