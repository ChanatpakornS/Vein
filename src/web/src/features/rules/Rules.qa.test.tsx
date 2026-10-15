import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { Track } from '@/lib/api/types';
import type { RuleSettings } from '@/lib/api/types';
import { setLanguage } from '@/lib/i18n';
import { medicine, nursing, root, units, ward } from '@/test/admin';
import { apiError, json, type Reply } from '@/test/fetch';
import { location } from '@/test/navigation';
import { renderAt } from '@/test/render';
import { defaultRules } from '@/test/rules';
import { serve } from '@/test/session';
import { RulesScreen } from './RulesScreen';

// QA acceptance tests for VEIN-079: the rules step shows any track's rules
// at any unit (AC-07, AC-43, AC-44), with the cutoff from Settings. They
// also restore what VEIN-040's removed read-only tests proved and still
// holds: the cutoff is the saved one, every Medicine default, and Thai.

const doctors: Track = {
  id: '00000000-0000-4000-8000-0000000000a0',
  name: 'Doctors',
  ranks: [{ id: '00000000-0000-4000-8000-0000000000a1', name: 'Intern', level: 1 }],
};

async function row(name: string) {
  return (await screen.findByRole('rowheader', { name })).closest('tr');
}

// api serves the setup data and answers GET /rules with at(track, unit),
// recording each "track unit" asked.
function api(
  at: (trackId: string, unitId: string) => RuleSettings,
  more: Record<string, Reply> = {},
  cutoff = 24,
) {
  const asked: string[] = [];
  const seen = serve({
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/tracks': () => json([nursing, doctors]),
    'GET /api/v1/settings': () =>
      json({ tradeCutoffHours: cutoff, defaultLanguage: 'th', line: { connected: false } }),
    'GET /api/v1/rules': (request) => {
      const q = new URL(request.url).searchParams;
      const trackId = q.get('trackId') ?? '';
      const unitId = q.get('unitId') ?? '';
      asked.push(`${trackId} ${unitId}`);
      return json(at(trackId, unitId));
    },
    ...more,
  });
  return { asked, seen };
}

describe('AC-07 the rules step (QA)', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-07/the cutoff row shows the hours saved in Settings, not a fixed 24', async () => {
    api((_, unit) => defaultRules(unit), {}, 36);
    renderAt(<RulesScreen />, '/admin/rules');
    await waitFor(async () => {
      expect(await row('Trade cutoff before the shift starts')).toHaveTextContent(
        '36 hBlocksSettings',
      );
    });
  });

  it('AC-07/rules in Thai: the cutoff from Settings and the link to Settings', async () => {
    setLanguage('th');
    api((_, unit) => defaultRules(unit), {}, 48);
    renderAt(<RulesScreen />, '/admin/rules');
    await waitFor(async () => {
      expect(await row('ปิดการแลกเวรก่อนเริ่มเวร')).toHaveTextContent('48 ชม.ห้ามการตั้งค่า');
    });
    expect(await row('สิทธิ์ในการรับเวร')).toHaveTextContent('เปิดเสมอห้ามเสมอ');
    expect(await row('โควตาการแลกเวรต่อเดือน')).toHaveTextContent('4 ครั้งต้องได้รับการยกเว้น');
    expect(screen.getByRole('link', { name: 'ตั้งเวลาปิดการแลกเวรที่การตั้งค่า' })).toHaveAttribute(
      'href',
      '/admin/settings',
    );
  });
});

describe('AC-44 the defaults (QA)', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-44/a track on the Medicine defaults shows every Medicine value and severity', async () => {
    api((_, unit) => defaultRules(unit, 'medicine'));
    renderAt(<RulesScreen />, '/admin/rules');
    expect(await row('Minimum rest between shifts')).toHaveTextContent(
      '8 hBlocksMedicine defaults',
    );
    expect(await row('Maximum continuous duty')).toHaveTextContent('24 hBlocksMedicine defaults');
    expect(await row('Maximum hours in any 7 days')).toHaveTextContent(
      '80 hNeeds an overrideMedicine defaults',
    );
    expect(await row('Maximum consecutive working days')).toHaveTextContent('7 daysBlocks');
    expect(await row('Monthly quota per shift type')).toHaveTextContent(
      'ช+บ at most 2Needs an override',
    );
    expect(await row('Monthly trade quota')).toHaveTextContent('4 tradesNeeds an override');
    expect(await row('Reason required on release')).toHaveTextContent('OffOn or off');
    expect(await row('On-top field visible')).toHaveTextContent('OnOn or off');
    expect(screen.getByLabelText('Defaults this track starts from')).toHaveValue('medicine');
  });

  it("AC-44/another track: choosing it asks for that track's rules and keeps it in the URL", async () => {
    const { asked } = api((track, unit) => {
      const b = defaultRules(unit, track === doctors.id ? 'medicine' : 'nursing');
      return { ...b, trackId: track };
    });
    renderAt(<RulesScreen />, '/admin/rules');
    expect(await row('Minimum rest between shifts')).toHaveTextContent('11 h');
    await userEvent.selectOptions(screen.getByLabelText('Track'), doctors.id);
    expect(location()).toBe(`/admin/rules?track=${doctors.id}`);
    await waitFor(async () => {
      expect(await row('Minimum rest between shifts')).toHaveTextContent(
        '8 hBlocksMedicine defaults',
      );
    });
    expect(asked).toEqual([`${nursing.id} ${root.id}`, `${doctors.id} ${root.id}`]);
  });

  it('AC-44/a refused switch of defaults shows the refusal and keeps the Nursing values', async () => {
    api((_, unit) => defaultRules(unit), {
      [`PUT /api/v1/rules/${nursing.id}/defaults`]: () => apiError(403, 'forbidden'),
    });
    renderAt(<RulesScreen />, '/admin/rules');
    await userEvent.selectOptions(
      await screen.findByLabelText('Defaults this track starts from'),
      'medicine',
    );
    expect(await screen.findByRole('alert')).toBeInTheDocument();
    expect(await row('Minimum rest between shifts')).toHaveTextContent(
      '11 hBlocksNursing defaults',
    );
  });
});

describe('AC-43 a unit below the root (QA)', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it("AC-43/a link with a track and a unit opens that unit's rules directly", async () => {
    const { asked } = api((track, unit) => {
      const b = { ...defaultRules(unit, 'medicine'), trackId: track };
      b.rules = b.rules.map((r) =>
        r.rule === 'week' ? { ...r, limit: 4500, from: medicine.id, locked: true } : r,
      );
      return b;
    });
    renderAt(<RulesScreen />, `/admin/rules?track=${doctors.id}&unit=${ward.id}`);
    expect(await row('Maximum hours in any 7 days')).toHaveTextContent(
      '75 hNeeds an overrideLocked at Medicine',
    );
    expect(screen.getByLabelText('Track')).toHaveValue(doctors.id);
    expect(screen.getByLabelText('Unit')).toHaveValue(ward.id);
    expect(asked).toEqual([`${doctors.id} ${ward.id}`]);
  });

  it('AC-43/a value inherited from the unit directly above names that unit', async () => {
    api((_, unit) => {
      const b = defaultRules(unit);
      b.rules = b.rules.map((r) =>
        r.rule === 'reason' ? { ...r, on: true, from: medicine.id } : r,
      );
      return b;
    });
    renderAt(<RulesScreen />, `/admin/rules?unit=${ward.id}`);
    const reason = await row('Reason required on release');
    expect(reason).toHaveTextContent('OnOn or offFrom Medicine');
    expect(within(reason as HTMLElement).queryByText(/own value/)).not.toBeInTheDocument();
  });
});
