import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { Rule, RuleSettings } from '../api/rules';
import { setLanguage } from '../i18n';
import { medicine, nursing, units, ward } from '../test/admin';
import { apiError, json, type Reply } from '../test/fetch';
import { renderAt } from '../test/render';
import { defaultRules } from '../test/rules';
import { serve } from '../test/session';
import { RulesScreen } from './RulesScreen';

const settings = { tradeCutoffHours: 24, defaultLanguage: 'th', line: { connected: false } };
const at = (rule: string) => `/api/v1/rules/${nursing.id}/${ward.id}/${rule}`;

// wardRules is the Nursing track's rules at the ward, each rule changed by
// change.
function wardRules(change: (r: Rule) => Rule = (r) => r): RuleSettings {
  const b = defaultRules(ward.id);
  return { ...b, rules: b.rules.map(change) };
}

// openWard serves the setup data, answers GET /rules with current() and
// the given replies, and opens the ward's rules.
async function openWard(current: () => RuleSettings, replies: Record<string, Reply> = {}) {
  const seen = serve({
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/tracks': () => json([nursing]),
    'GET /api/v1/settings': () => json(settings),
    'GET /api/v1/rules': () => json(current()),
    ...replies,
  });
  renderAt(<RulesScreen />, `/admin/rules?unit=${ward.id}`);
  await screen.findByRole('rowheader', { name: 'Minimum rest between shifts' });
  return seen;
}

// writes are the requests that change something.
function writes(seen: { method: string; path: string; body: unknown }[]) {
  return seen.filter((r) => r.method !== 'GET');
}

describe('AC-43 changing a rule at a unit', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-43 sets the minimum rest to the minute, and locks it for the units below', async () => {
    let current = wardRules();
    const seen = await openWard(() => current, {
      [`PUT ${at('rest')}`]: () => {
        current = wardRules((r) =>
          r.rule === 'rest'
            ? {
                ...r,
                severity: 'warn',
                limit: 659,
                from: ward.id,
                locked: true,
                own: { severity: 'warn', limit: 659, locked: true },
              }
            : r,
        );
        return json(current);
      },
    });
    await userEvent.click(
      screen.getByRole('button', { name: 'Change Minimum rest between shifts' }),
    );
    expect(
      screen.getByRole('heading', { name: 'Change: Minimum rest between shifts' }),
    ).toHaveFocus();
    expect(screen.getByLabelText('Hours')).toHaveValue(11);
    expect(screen.getByLabelText('Minutes')).toHaveValue(0);
    await userEvent.clear(screen.getByLabelText('Hours'));
    await userEvent.type(screen.getByLabelText('Hours'), '10');
    await userEvent.clear(screen.getByLabelText('Minutes'));
    await userEvent.type(screen.getByLabelText('Minutes'), '59');
    await userEvent.selectOptions(screen.getByLabelText('When broken'), 'warn');
    await userEvent.click(screen.getByLabelText('Lock it: the units below cannot change it'));
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(screen.queryByRole('button', { name: 'Save' })).not.toBeInTheDocument();
    });
    expect(writes(seen)).toEqual([
      { method: 'PUT', path: at('rest'), body: { severity: 'warn', limit: 659, locked: true } },
    ]);
    const row = screen
      .getByRole('rowheader', { name: 'Minimum rest between shifts' })
      .closest('tr');
    await waitFor(() => {
      expect(row).toHaveTextContent('10 h 59 minWarnsSet here, locked for the units below');
    });
  });

  it('AC-43 offers no change of a rule a unit above locked', async () => {
    await openWard(() =>
      wardRules((r) =>
        r.rule === 'days' ? { ...r, limit: 6, from: medicine.id, locked: true } : r,
      ),
    );
    const row = screen
      .getByRole('rowheader', { name: 'Maximum consecutive working days' })
      .closest('tr');
    expect(row).toHaveTextContent('Locked at Medicine');
    expect(row && within(row).queryByRole('button')).toBeNull();
    expect(
      screen.getByRole('button', { name: 'Change Maximum continuous duty' }),
    ).toBeInTheDocument();
  });

  it("AC-43 removes the unit's own value, so it has the value from above again", async () => {
    let current = wardRules((r) =>
      r.rule === 'duty'
        ? { ...r, limit: 600, from: ward.id, own: { severity: 'block', limit: 600, locked: false } }
        : r,
    );
    const seen = await openWard(() => current, {
      [`DELETE ${at('duty')}`]: () => {
        current = wardRules();
        return json(current);
      },
    });
    await userEvent.click(screen.getByRole('button', { name: 'Change Maximum continuous duty' }));
    expect(screen.getByLabelText('Hours')).toHaveValue(10);
    await userEvent.click(screen.getByRole('button', { name: 'Use the value from above' }));
    const row = screen.getByRole('rowheader', { name: 'Maximum continuous duty' }).closest('tr');
    await waitFor(() => {
      expect(row).toHaveTextContent('12 hBlocksNursing defaults');
    });
    expect(writes(seen)).toEqual([{ method: 'DELETE', path: at('duty'), body: undefined }]);
  });

  it('AC-43 offers to use the value from above only where the unit has its own', async () => {
    await openWard(() => wardRules());
    await userEvent.click(screen.getByRole('button', { name: 'Change Monthly trade quota' }));
    expect(screen.getByLabelText('Trades a month, at most')).toHaveValue(4);
    expect(
      screen.queryByRole('button', { name: 'Use the value from above' }),
    ).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(screen.queryByRole('heading', { name: /^Change:/ })).not.toBeInTheDocument();
  });

  it('AC-43 edits the lines of the shift-type quota', async () => {
    const seen = await openWard(() => wardRules(), {
      [`PUT ${at('type_quota')}`]: () => json(wardRules()),
    });
    await userEvent.click(
      screen.getByRole('button', { name: 'Change Monthly quota per shift type' }),
    );
    expect(screen.getByLabelText('Shift codes, joined with +, line 1')).toHaveValue('ช+บ');
    await userEvent.clear(screen.getByLabelText('Days a month, line 1'));
    await userEvent.type(screen.getByLabelText('Days a month, line 1'), '3');
    await userEvent.click(screen.getByRole('button', { name: 'Add a line' }));
    await userEvent.type(screen.getByLabelText('Shift codes, joined with +, line 2'), 'ด');
    await userEvent.clear(screen.getByLabelText('Days a month, line 2'));
    await userEvent.type(screen.getByLabelText('Days a month, line 2'), '8');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(writes(seen)).toHaveLength(1);
    });
    expect(writes(seen)[0]?.body).toEqual({
      severity: 'override',
      quotas: [
        { codes: ['ช', 'บ'], max: 3 },
        { codes: ['ด'], max: 8 },
      ],
      locked: false,
    });
  });

  it('AC-43 turns a toggle on', async () => {
    const seen = await openWard(() => wardRules(), {
      [`PUT ${at('reason')}`]: () => json(wardRules()),
    });
    await userEvent.click(
      screen.getByRole('button', { name: 'Change Reason required on release' }),
    );
    expect(screen.queryByLabelText('When broken')).not.toBeInTheDocument();
    await userEvent.click(screen.getByLabelText('On'));
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(writes(seen)).toEqual([
        { method: 'PUT', path: at('reason'), body: { on: true, locked: false } },
      ]);
    });
  });

  it('AC-43 explains a refusal, and keeps the form open', async () => {
    await openWard(() => wardRules(), {
      [`PUT ${at('week')}`]: () => apiError(409, 'rule_locked'),
    });
    await userEvent.click(
      screen.getByRole('button', { name: 'Change Maximum hours in any 7 days' }),
    );
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'A unit above has locked this rule, so it cannot be changed here.',
    );
    expect(screen.getByRole('button', { name: 'Save' })).toBeInTheDocument();
  });

  it('AC-43 explains a field the rule is missing, and keeps the form open', async () => {
    await openWard(() => wardRules(), {
      [`PUT ${at('days')}`]: () => apiError(422, 'rule_field_invalid', { field: 'limit' }),
    });
    await userEvent.click(
      screen.getByRole('button', { name: 'Change Maximum consecutive working days' }),
    );
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      "The rule's limit is missing, or this rule does not take it.",
    );
    expect(screen.getByRole('button', { name: 'Save' })).toBeInTheDocument();
  });

  it('AC-43 sends exactly the fields each kind of rule uses', async () => {
    const seen = await openWard(() => wardRules(), {
      [`PUT ${at('days')}`]: () => json(wardRules()),
    });
    await userEvent.click(
      screen.getByRole('button', { name: 'Change Maximum consecutive working days' }),
    );
    expect(screen.getByLabelText('Days in a row, at most')).toHaveValue(7);
    await userEvent.clear(screen.getByLabelText('Days in a row, at most'));
    await userEvent.type(screen.getByLabelText('Days in a row, at most'), '6');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(writes(seen)).toEqual([
        { method: 'PUT', path: at('days'), body: { severity: 'block', limit: 6, locked: false } },
      ]);
    });
  });

  it('AC-43 closes the form when the unit changes', async () => {
    await openWard(() => wardRules());
    await userEvent.click(
      screen.getByRole('button', { name: 'Change Minimum rest between shifts' }),
    );
    expect(screen.getByRole('heading', { name: /^Change:/ })).toBeInTheDocument();
    await userEvent.selectOptions(screen.getByLabelText('Unit'), medicine.id);
    await waitFor(() => {
      expect(screen.queryByRole('heading', { name: /^Change:/ })).not.toBeInTheDocument();
    });
  });

  it('AC-43 changes a rule in Thai', async () => {
    setLanguage('th');
    await openWardThai();
    expect(screen.getByLabelText('ชั่วโมง')).toHaveValue(11);
    expect(screen.getByRole('button', { name: 'บันทึก' })).toBeInTheDocument();
  });
});

// openWardThai opens the ward's rules in Thai and the form of the minimum
// rest.
async function openWardThai() {
  serve({
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/tracks': () => json([nursing]),
    'GET /api/v1/settings': () => json(settings),
    'GET /api/v1/rules': () => json(wardRules()),
  });
  renderAt(<RulesScreen />, `/admin/rules?unit=${ward.id}`);
  await userEvent.click(
    await screen.findByRole('button', { name: 'แก้ไข เวลาพักขั้นต่ำระหว่างเวร' }),
  );
}
