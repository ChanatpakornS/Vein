import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { RuleSettings } from '@/lib/api/types';
import { setLanguage } from '@/lib/i18n';
import { medicine, nursing, root, units, ward } from '@/test/admin';
import { apiError, json } from '@/test/fetch';
import { location } from '@/test/navigation';
import { renderAt } from '@/test/render';
import { defaultRules } from '@/test/rules';
import { serve } from '@/test/session';
import { RulesScreen } from './RulesScreen';

const settings = { tradeCutoffHours: 24, defaultLanguage: 'th', line: { connected: false } };

// row is the table row of the rule named name, once it shows.
async function row(name: string) {
  return (await screen.findByRole('rowheader', { name })).closest('tr');
}

// serveRules serves the setup data and answers each GET /rules with at,
// for the unit the request names; it returns what was asked.
function serveRules(at: (unitId: string) => RuleSettings, more = {}) {
  const asked: string[] = [];
  const seen = serve({
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/tracks': () => json([nursing]),
    'GET /api/v1/settings': () => json(settings),
    'GET /api/v1/rules': (request) => {
      const q = new URL(request.url).searchParams;
      asked.push(`${q.get('trackId') ?? ''} ${q.get('unitId') ?? ''}`);
      return json(at(q.get('unitId') ?? ''));
    },
    ...more,
  });
  return { asked, seen };
}

describe('AC-44 the rules a new organisation starts with', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-44 shows every rule of the first track at the root, from the Nursing defaults', async () => {
    const { asked } = serveRules((unit) => defaultRules(unit));
    renderAt(<RulesScreen />, '/admin/rules');
    expect(await row('Minimum rest between shifts')).toHaveTextContent(
      '11 hBlocksNursing defaults',
    );
    expect(await row('Maximum continuous duty')).toHaveTextContent('12 hBlocks');
    expect(await row('Maximum hours in any 7 days')).toHaveTextContent('60 hNeeds an override');
    expect(await row('Maximum consecutive working days')).toHaveTextContent('7 daysBlocks');
    expect(await row('Monthly quota per shift type')).toHaveTextContent(
      'ช+บ at most 2Needs an override',
    );
    expect(await row('Monthly trade quota')).toHaveTextContent('4 tradesNeeds an override');
    expect(await row('Reason required on release')).toHaveTextContent('OffOn or off');
    expect(await row('On-top field visible')).toHaveTextContent('OnOn or off');
    expect(await row('Eligibility')).toHaveTextContent('Always onBlocksAlways');
    expect(await row('No overlapping shifts')).toHaveTextContent('Always onBlocksAlways');
    await waitFor(async () => {
      expect(await row('Trade cutoff before the shift starts')).toHaveTextContent(
        '24 hBlocksSettings',
      );
    });
    expect(screen.getAllByRole('rowheader')).toHaveLength(11);
    expect(asked).toEqual([`${nursing.id} ${root.id}`]);
    expect(screen.getByLabelText('Defaults this track starts from')).toHaveValue('nursing');
  });

  it('AC-44 starts a track from the Medicine defaults', async () => {
    let profile: 'nursing' | 'medicine' = 'nursing';
    const { seen } = serveRules((unit) => defaultRules(unit, profile), {
      [`PUT /api/v1/rules/${nursing.id}/defaults`]: () => {
        profile = 'medicine';
        return json(defaultRules(root.id, 'medicine'));
      },
    });
    renderAt(<RulesScreen />, '/admin/rules');
    await userEvent.selectOptions(
      await screen.findByLabelText('Defaults this track starts from'),
      'medicine',
    );
    await waitFor(async () => {
      expect(await row('Minimum rest between shifts')).toHaveTextContent(
        '8 hBlocksMedicine defaults',
      );
    });
    expect(seen).toContainEqual({
      method: 'PUT',
      path: `/api/v1/rules/${nursing.id}/defaults`,
      body: { defaults: 'medicine' },
    });
  });

  it('AC-44 shows the rules in Thai', async () => {
    setLanguage('th');
    serveRules((unit) => defaultRules(unit));
    renderAt(<RulesScreen />, '/admin/rules');
    expect(await row('เวลาพักขั้นต่ำระหว่างเวร')).toHaveTextContent(
      '11 ชม.ห้ามค่าเริ่มต้นของพยาบาล',
    );
    expect(await row('โควตาต่อเดือนตามประเภทเวร')).toHaveTextContent(
      'ช+บ ไม่เกิน 2ต้องได้รับการยกเว้น',
    );
    expect(await row('ทำงานติดต่อกันได้ไม่เกิน (วัน)')).toHaveTextContent('7 วัน');
  });
});

describe("AC-43 where a unit's rules come from", () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it("AC-43 shows a ward's own, inherited and locked rules", async () => {
    const atWard = (): RuleSettings => {
      const b = defaultRules(ward.id);
      b.rules = b.rules.map((r) => {
        switch (r.rule) {
          case 'rest':
            return { ...r, limit: 630, severity: 'warn', from: medicine.id, locked: true };
          case 'duty':
            return {
              ...r,
              limit: 600,
              from: ward.id,
              own: { severity: 'block', limit: 600, locked: false },
            };
          case 'week':
            return { ...r, limit: 3000, from: root.id };
          case 'days':
            return {
              ...r,
              limit: 6,
              from: medicine.id,
              locked: true,
              own: { severity: 'block', limit: 5, locked: false },
            };
          case 'trade_quota':
            return {
              ...r,
              limit: 1,
              from: ward.id,
              locked: true,
              own: { severity: 'override', limit: 1, locked: true },
            };
          default:
            return r;
        }
      });
      return b;
    };
    const { asked } = serveRules((unit) => (unit === ward.id ? atWard() : defaultRules(unit)));
    renderAt(<RulesScreen />, '/admin/rules');
    await userEvent.selectOptions(await screen.findByLabelText('Unit'), ward.id);
    expect(location()).toBe(`/admin/rules?unit=${ward.id}`);
    await waitFor(async () => {
      expect(await row('Minimum rest between shifts')).toHaveTextContent(
        '10 h 30 minWarnsLocked at Medicine',
      );
    });
    expect(await row('Maximum continuous duty')).toHaveTextContent('10 hBlocksSet here');
    expect(await row('Maximum hours in any 7 days')).toHaveTextContent(
      '50 hNeeds an overrideFrom Wattana',
    );
    expect(await row('Maximum consecutive working days')).toHaveTextContent(
      "6 daysBlocksLocked at Medicine (this unit's own value is not used)",
    );
    expect(await row('Monthly trade quota')).toHaveTextContent(
      '1 tradeNeeds an overrideSet here, locked for the units below',
    );
    expect(asked).toContain(`${nursing.id} ${ward.id}`);
  });
});

describe('AC-07 the rules step', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-07 points to Settings for the cutoff when the settings cannot be read', async () => {
    serveRules((unit) => defaultRules(unit), {
      'GET /api/v1/settings': () => apiError(403, 'forbidden'),
    });
    renderAt(<RulesScreen />, '/admin/rules');
    await waitFor(async () => {
      expect(await row('Trade cutoff before the shift starts')).toHaveTextContent(
        'Set in SettingsBlocks',
      );
    });
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Set the trade cutoff in Settings' })).toHaveAttribute(
      'href',
      '/admin/settings',
    );
  });

  it('AC-07 asks for a track first when there is none', async () => {
    serveRules((unit) => defaultRules(unit), { 'GET /api/v1/tracks': () => json([]) });
    renderAt(<RulesScreen />, '/admin/rules');
    expect(await screen.findByText('There are no tracks yet.')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Add a track first' })).toHaveAttribute(
      'href',
      '/admin/tracks',
    );
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
  });

  it('AC-07 shows a refusal to read a unit the admin does not manage', async () => {
    serveRules((unit) => defaultRules(unit), {
      'GET /api/v1/rules': () => apiError(403, 'forbidden'),
    });
    renderAt(<RulesScreen />, '/admin/rules');
    expect(await screen.findByRole('alert')).toBeInTheDocument();
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
  });
});

describe('AC-43 the rules step with links and units that do not fit', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-43 falls back to the first track and the root for a track or unit that is not listed', async () => {
    const { asked } = serveRules((unit) => defaultRules(unit));
    renderAt(<RulesScreen />, '/admin/rules?track=00000000-0000-4000-8000-0000000000ff&unit=abc');
    expect(await row('Minimum rest between shifts')).toHaveTextContent(
      '11 hBlocksNursing defaults',
    );
    expect(screen.getByLabelText('Track')).toHaveValue(nursing.id);
    expect(screen.getByLabelText('Unit')).toHaveValue(root.id);
    expect(asked).toEqual([`${nursing.id} ${root.id}`]);
  });

  it('AC-43 shows that the rules are loading while another unit is asked for', async () => {
    let release = () => {};
    const slow = new Promise<void>((resolve) => {
      release = resolve;
    });
    serveRules((unit) => defaultRules(unit), {
      'GET /api/v1/rules': async (request: Request) => {
        const unit = new URL(request.url).searchParams.get('unitId') ?? '';
        if (unit === ward.id) {
          await slow;
        }
        return json(defaultRules(unit));
      },
    });
    renderAt(<RulesScreen />, '/admin/rules');
    expect(await row('Minimum rest between shifts')).toHaveTextContent('11 h');
    expect(screen.queryByText('Loading…')).not.toBeInTheDocument();
    await userEvent.selectOptions(screen.getByLabelText('Unit'), ward.id);
    expect(await screen.findByText('Loading…')).toBeInTheDocument();
    release();
    expect(await row('Minimum rest between shifts')).toHaveTextContent('11 h');
    expect(screen.queryByText('Loading…')).not.toBeInTheDocument();
  });

  it('AC-44 offers to switch the defaults only at the root', async () => {
    const { seen } = serveRules((unit) => defaultRules(unit));
    renderAt(<RulesScreen />, `/admin/rules?unit=${ward.id}`);
    expect(await row('Minimum rest between shifts')).toHaveTextContent('11 h');
    expect(screen.queryByLabelText('Defaults this track starts from')).not.toBeInTheDocument();
    await userEvent.selectOptions(screen.getByLabelText('Unit'), root.id);
    expect(await screen.findByLabelText('Defaults this track starts from')).toHaveValue('nursing');
    expect(seen.filter((r) => r.method === 'PUT')).toEqual([]);
  });

  it('AC-43 shows a dash for a missing limit and the id of a unit not listed', async () => {
    const gone = '00000000-0000-4000-8000-0000000000ee';
    serveRules((unit) => {
      const b = defaultRules(unit);
      b.rules = b.rules.map((r) => {
        switch (r.rule) {
          case 'rest':
            return { rule: 'rest', severity: 'block', locked: false };
          case 'week':
            return { ...r, from: gone };
          default:
            return r;
        }
      });
      return b;
    });
    renderAt(<RulesScreen />, '/admin/rules');
    expect(await row('Minimum rest between shifts')).toHaveTextContent('—Blocks');
    expect(await row('Maximum hours in any 7 days')).toHaveTextContent(`From ${gone}`);
  });
});
