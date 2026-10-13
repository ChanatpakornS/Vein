import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { ImportedShift, Roster, RosterImportResult, Shift } from '../api/roster';
import { maxRosterFileBytes } from '../api/roster';
import { setLanguage } from '../i18n';
import { morning, nursing, units, ward } from '../test/admin';
import { apiError, json, type Reply } from '../test/fetch';
import { renderAt } from '../test/render';
import { ann, month, night, roster, rosterPath, shift } from '../test/roster';
import { serve, session } from '../test/session';
import { RosterScreen } from './RosterScreen';

// QA acceptance tests for VEIN-050 (AC-13, AC-16) beside the developer's.
// The month is the fixture's plain data in the URL: nothing reads the clock.

const manager = session({
  units: [ward.id],
  grants: [{ unitId: ward.id, permissions: ['roster.view', 'roster.manage'] }],
});
const viewer = session({
  units: [ward.id],
  grants: [{ unitId: ward.id, permissions: ['roster.view'] }],
});
const xlsx = new File([new Uint8Array([0x50, 0x4b, 0x03, 0x04])], 'roster.xlsx');
const importPath = `${rosterPath()}/import`;

function open(
  replies: Record<string, Reply>,
  current: () => Roster = () => roster({ canManage: true }),
  who = manager,
) {
  return serve({
    'GET /api/v1/org': () =>
      json({ name: 'Wattana', slug: 'wattana', defaultLanguage: 'th', timeZone: 'Asia/Bangkok' }),
    'GET /api/v1/session': () => json(who),
    'GET /api/v1/units': () => json(units),
    'GET /api/v1/shift-types': () => json([morning, night]),
    'GET /api/v1/tracks': () => json([nursing]),
    [`GET ${rosterPath()}`]: () => json(current()),
    ...replies,
  });
}

function imported(s: Shift): ImportedShift {
  return {
    date: s.date,
    shiftTypeId: s.shiftTypeId,
    ...(s.holderId ? { holderId: s.holderId } : {}),
    startsAt: s.startsAt,
    endsAt: s.endsAt,
  };
}

function result(overrides: Partial<RosterImportResult> = {}): RosterImportResult {
  return {
    applied: false,
    status: 'published',
    revision: 3,
    addedCount: 0,
    removedCount: 0,
    kept: 2,
    added: [],
    removed: [],
    problemCount: 0,
    problems: [],
    conflictCount: 0,
    conflicts: [],
    planFingerprint: 'fp-qa',
    ...overrides,
  };
}

function answer(preview: () => Response, applied: () => Response = () => json(result())): Reply {
  return async (request) => {
    const body: unknown = await request.json();
    return typeof body === 'object' && body !== null && 'apply' in body && body.apply === true
      ? applied()
      : preview();
  };
}

async function check(label: string, button: string, file: File = xlsx) {
  await userEvent.upload(await screen.findByLabelText(label), file);
  await userEvent.click(screen.getByRole('button', { name: button }));
}

function texts(list: HTMLElement): (string | null)[] {
  return within(list)
    .getAllByRole('listitem')
    .map((li) => li.textContent);
}

const added = shift('00000000-0000-4000-8000-000000000061', ann.id, morning, 3);
const problems = [
  { line: 2, column: 'E', day: 3, code: 'code_unknown' },
  { line: 3, column: 'A', code: 'staff_id_unknown' },
  { line: 4, column: 'C', day: 1, code: 'not_member' },
  { line: 5, column: 'F', day: 4, code: 'shift_overlap' },
  { line: 6, column: 'AG', day: 31, code: 'day_outside_month' },
  { line: 7, column: '', code: 'cell_outside_template' },
  { line: 8, column: 'D', day: 2, code: 'a_code_from_a_newer_api' },
];

describe('AC-13 QA: import validation in the browser', () => {
  afterEach(() => {
    setLanguage('en');
    vi.restoreAllMocks();
  });

  it.each([
    [
      'en',
      ['Roster file', 'Check the file', 'What the file does'],
      [
        'Line 2, E: no shift type of the person’s track has this code here',
        'Line 3, A: no one has this staff ID',
        'Line 4, C: this person is not a member of the unit',
        'Line 5, F: overlaps another shift of the same person',
        'Line 6, AG: the month has no such day',
        'Line 7, the whole row: something is past the month’s last day',
        'Line 8, D: this cell cannot be used',
      ],
      '7 rows or days are left out; the roster keeps their shifts as they are:',
    ],
    [
      'th',
      ['ไฟล์ตารางเวร', 'ตรวจไฟล์', 'สิ่งที่ไฟล์จะเปลี่ยน'],
      [
        'บรรทัด 2, E: ไม่มีประเภทเวรของสายงานนี้ที่ใช้รหัสนี้ที่หน่วยงานนี้',
        'บรรทัด 3, A: ไม่มีผู้ใดใช้รหัสพนักงานนี้',
        'บรรทัด 4, C: บุคคลนี้ไม่ได้เป็นสมาชิกของหน่วยงาน',
        'บรรทัด 5, F: ทับซ้อนกับเวรอื่นของบุคคลเดียวกัน',
        'บรรทัด 6, AG: เดือนนี้ไม่มีวันนี้',
        'บรรทัด 7, ทั้งแถว: มีข้อมูลเลยวันสุดท้ายของเดือน',
        'บรรทัด 8, D: ใช้ช่องนี้ไม่ได้',
      ],
      'ข้าม 7 แถวหรือวัน โดยคงเวรเดิมไว้:',
    ],
  ] as const)(
    'AC-13/every problem is shown by line and column in %s, never as its code',
    async (lng, [label, button, region], want, heading) => {
      setLanguage(lng);
      open({
        [`POST ${importPath}`]: answer(() =>
          // The last code is one this app does not know, so the answer is
          // built past the generated type.
          json({
            ...result({ addedCount: 1, added: [imported(added)], problemCount: problems.length }),
            problems,
          }),
        ),
      });
      renderAt(<RosterScreen />, `/roster?month=${month}`);
      await check(label, button);
      const preview = await screen.findByRole('region', { name: region });
      expect(within(preview).getByRole('heading', { name: heading })).toBeInTheDocument();
      const lists = within(preview).getAllByRole('list');
      expect(lists.map(texts)).toContainEqual(want);
      expect(preview.textContent).not.toMatch(
        /code_unknown|staff_id_unknown|not_member|shift_overlap|day_outside_month|cell_outside_template|a_code_from_a_newer_api/,
      );
    },
  );

  it('AC-13/a file exactly at the size limit is checked, one byte over is never sent', async () => {
    setLanguage('en');
    const seen = open({ [`POST ${importPath}`]: answer(() => json(result())) });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    await check(
      'Roster file',
      'Check the file',
      new File([new Uint8Array(maxRosterFileBytes)], 'max.xlsx'),
    );
    expect(await screen.findByText('The file changes nothing in the roster.')).toBeInTheDocument();
    expect(screen.queryByText(/This file is too large/)).not.toBeInTheDocument();
    const sent = seen.filter((r) => r.path === importPath);
    expect(sent).toHaveLength(1);
    // The whole body, with the longest revision and fingerprint, fits the
    // API's 4 MiB.
    const body = sent[0]?.body as { file: string };
    expect(body.file.length).toBe((maxRosterFileBytes / 3) * 4);
    expect(
      JSON.stringify({
        ...body,
        apply: true,
        revision: -2147483648,
        planFingerprint: 'f'.repeat(64),
      }).length,
    ).toBeLessThanOrEqual(4 << 20);

    await userEvent.upload(
      screen.getByLabelText('Roster file'),
      new File([new Uint8Array(maxRosterFileBytes + 1)], 'over.xlsx'),
    );
    expect(screen.getByText(/This file is too large/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Check the file' })).toBeDisabled();
    expect(seen.filter((r) => r.path === importPath)).toHaveLength(1);
  });

  it('AC-13/the template button fetches this unit’s month, and an unknown refusal is not shown as a code', async () => {
    setLanguage('th');
    const seen = open({ [`GET ${rosterPath()}/template`]: () => apiError(500, 'internal') });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    await userEvent.click(
      await screen.findByRole('button', { name: 'ดาวน์โหลดแม่แบบของเดือนนี้' }),
    );
    const alert = await screen.findByRole('alert');
    expect(alert.textContent).not.toBe('');
    expect(alert.textContent).not.toContain('internal');
    expect(seen.filter((r) => r.path === `${rosterPath()}/template`)).toHaveLength(1);
  });

  it('AC-13/a viewer without roster.manage is offered no template, upload or import, and nothing is asked', async () => {
    setLanguage('en');
    const seen = open({}, () => roster({ canManage: false }), viewer);
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    expect(await screen.findByRole('region', { name: 'The unit’s month' })).toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: 'Import from Excel' })).not.toBeInTheDocument();
    expect(screen.queryByLabelText('Roster file')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Check the file' })).not.toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Download the month’s template' }),
    ).not.toBeInTheDocument();
    expect(seen.filter((r) => r.path.startsWith(`${rosterPath()}/`))).toHaveLength(0);
  });
});

describe('AC-16 QA: re-import after publish in the browser', () => {
  afterEach(() => {
    setLanguage('en');
    vi.restoreAllMocks();
  });

  const traded: Shift = {
    ...shift('00000000-0000-4000-8000-000000000052', ann.id, morning, 2),
    traded: true,
  };
  const vacancy: Shift = shift('00000000-0000-4000-8000-000000000057', '', night, 9);
  delete vacancy.holderId;

  it.each([
    [
      'en',
      ['Roster file', 'Check the file', 'What the file does', 'Import into the roster'],
      'Traded shifts and open shifts the file would change; they stay as they are:',
      [/^Ann · .*Nov 2, 2026 · ช$/, /^Open shift · .*Nov 9, 2026 · ด$/],
    ],
    [
      'th',
      ['ไฟล์ตารางเวร', 'ตรวจไฟล์', 'สิ่งที่ไฟล์จะเปลี่ยน', 'นำเข้าตารางเวร'],
      'เวรที่แลกไปแล้วและเวรว่างที่ไฟล์จะเปลี่ยน จะคงไว้ตามเดิม:',
      [/^Ann · .* · ช$/, /^เวรว่าง · .* · ด$/],
    ],
  ] as const)(
    'AC-16/protected shifts are listed as conflicts in %s, and apply sends the preview’s planFingerprint and revision',
    async (lng, [label, button, region, apply], heading, rows) => {
      setLanguage(lng);
      const seen = open(
        {
          [`POST ${importPath}`]: answer(
            () =>
              json(
                result({
                  revision: 7,
                  planFingerprint: 'fp-ac16',
                  addedCount: 1,
                  added: [imported(added)],
                  conflictCount: 2,
                  conflicts: [traded, vacancy],
                }),
              ),
            () =>
              json(
                result({
                  applied: true,
                  revision: 8,
                  addedCount: 1,
                  added: [imported(added)],
                  conflictCount: 2,
                  conflicts: [traded, vacancy],
                }),
              ),
          ),
        },
        () =>
          roster({ canManage: true, revision: 7, shifts: [roster().shifts[0] ?? traded, traded] }),
      );
      renderAt(<RosterScreen />, `/roster?month=${month}`);
      await check(label, button);
      const preview = await screen.findByRole('region', { name: region });
      const conflictsHeading = within(preview).getByRole('heading', { name: heading });
      const list = conflictsHeading.nextElementSibling as HTMLElement;
      const got = texts(list);
      expect(got).toHaveLength(2);
      rows.forEach((re, i) => {
        expect(got[i]).toMatch(re);
      });
      await userEvent.click(within(preview).getByRole('button', { name: apply }));
      await screen.findByRole('status');
      const sent = seen.filter((r) => r.path === importPath).map((r) => r.body);
      expect(sent).toEqual([
        { file: 'UEsDBA==', apply: false, revision: 0 },
        { file: 'UEsDBA==', apply: true, revision: 7, planFingerprint: 'fp-ac16' },
      ]);
    },
  );

  it('AC-16/a stale preview is refused in Thai, imports nothing more, and the next check can be imported', async () => {
    setLanguage('th');
    let applies = 0;
    let fingerprint = 'fp-old';
    const seen = open({
      [`POST ${importPath}`]: answer(
        () =>
          json(
            result({
              planFingerprint: fingerprint,
              conflictCount: 1,
              conflicts: [traded],
              addedCount: 1,
              added: [imported(added)],
            }),
          ),
        () => {
          applies++;
          if (applies === 1) {
            fingerprint = 'fp-new';
            return apiError(409, 'roster_stale');
          }
          return json(result({ applied: true, revision: 4, addedCount: 1 }));
        },
      ),
    });
    renderAt(<RosterScreen />, `/roster?month=${month}`);
    await check('ไฟล์ตารางเวร', 'ตรวจไฟล์');
    const preview = await screen.findByRole('region', { name: 'สิ่งที่ไฟล์จะเปลี่ยน' });
    await userEvent.click(within(preview).getByRole('button', { name: 'นำเข้าตารางเวร' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'ตารางเวรหรือบุคลากรเปลี่ยนไปหลังจากตรวจไฟล์ จึงยังไม่ได้นำเข้า กรุณาตรวจไฟล์อีกครั้ง',
    );
    expect(screen.queryByRole('button', { name: 'นำเข้าตารางเวร' })).not.toBeInTheDocument();
    expect(screen.queryByRole('status')).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'ตรวจไฟล์' }));
    const again = await screen.findByRole('region', { name: 'สิ่งที่ไฟล์จะเปลี่ยน' });
    await waitFor(() => {
      expect(within(again).getByRole('button', { name: 'นำเข้าตารางเวร' })).toBeEnabled();
    });
    await userEvent.click(within(again).getByRole('button', { name: 'นำเข้าตารางเวร' }));
    expect(await screen.findByRole('status')).toBeInTheDocument();
    const applied = seen
      .filter((r) => r.path === importPath)
      .map((r) => r.body as { apply: boolean; planFingerprint?: string })
      .filter((b) => b.apply);
    expect(applied.map((b) => b.planFingerprint)).toEqual(['fp-old', 'fp-new']);
  });
});
