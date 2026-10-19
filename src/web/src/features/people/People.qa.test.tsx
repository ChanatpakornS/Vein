import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { PersonDetail } from '@/lib/api/types';
import { maxImportFileBytes } from './api';
import { setLanguage } from '@/lib/i18n';
import { medicine, nursing, root, units, ward } from '@/test/admin';
import { apiError, json, type Reply } from '@/test/fetch';
import { renderAt } from '@/test/render';
import { serve } from '@/test/session';
import { PeopleScreen } from './PeopleScreen';

// QA acceptance tests for AC-05 as VEIN-038 scopes it: an Org Admin imports
// a staff list, lists people, switches them off and on, gives a one-time
// code and manages their other units, all through /admin/people. A fake API
// keeps the people it holds, so what the screen shows after a change is
// what the API then holds.

const uuid = (n: number) => `00000000-0000-4000-8000-${String(n).padStart(12, '0')}`;
const pn = nursing.ranks[0]?.id ?? '';
const rn = nursing.ranks[1]?.id ?? '';

const somchai: PersonDetail = {
  id: uuid(30),
  staffId: 'N001',
  name: 'สมชาย ใจดี',
  trackId: nursing.id,
  rankId: rn,
  homeUnitId: ward.id,
  secondaryUnitIds: [],
  active: true,
  erased: false,
};
const malee: PersonDetail = {
  id: uuid(31),
  staffId: 'N002',
  name: 'Malee',
  trackId: nursing.id,
  rankId: pn,
  homeUnitId: medicine.id,
  secondaryUnitIds: [ward.id],
  active: true,
  erased: false,
};

// deferred is a reply the test answers when it chooses, so a screen can be
// seen while it waits.
function deferred() {
  let answer: (r: Response) => void = () => undefined;
  const reply = new Promise<Response>((resolve) => {
    answer = resolve;
  });
  return { reply: () => reply, answer };
}

// fakePeople is the API's people with its rules: a person is in their home
// unit once and in another unit at most once, the home unit is never
// removed, and a switched-off person gets no code.
function fakePeople(initial: PersonDetail[], extra: Record<string, Reply> = {}) {
  let people = initial.map((p) => ({ ...p, secondaryUnitIds: [...p.secondaryUnitIds] }));
  const codes: string[] = [];
  const replies: Record<string, Reply> = {
    'GET /api/v1/people': () => json({ people }),
    'GET /api/v1/tracks': () => json([nursing]),
    'GET /api/v1/units': () => json(units),
  };
  const ids = [...initial.map((p) => p.id), uuid(40), uuid(41)];
  for (const id of ids) {
    replies[`PUT /api/v1/people/${id}/active`] = async (r) => {
      const body = (await r.json()) as { active: boolean };
      people = people.map((p) => (p.id === id ? { ...p, active: body.active } : p));
      return json(people.find((p) => p.id === id));
    };
    replies[`POST /api/v1/people/${id}/memberships`] = async (r) => {
      const body = (await r.json()) as { unitId: string };
      const p = people.find((x) => x.id === id);
      if (!p) return apiError(404, 'not_found');
      if (p.homeUnitId === body.unitId || p.secondaryUnitIds.includes(body.unitId)) {
        return apiError(409, 'already_member');
      }
      p.secondaryUnitIds.push(body.unitId);
      return json(p);
    };
    for (const u of units) {
      replies[`DELETE /api/v1/people/${id}/memberships/${u.id}`] = () => {
        const p = people.find((x) => x.id === id);
        if (!p) return apiError(404, 'not_found');
        if (p.homeUnitId === u.id) return apiError(409, 'home_membership');
        p.secondaryUnitIds = p.secondaryUnitIds.filter((x) => x !== u.id);
        return json(p);
      };
    }
    replies[`POST /api/v1/people/${id}/invite`] = () => {
      const p = people.find((x) => x.id === id);
      if (!p?.active) return apiError(409, 'person_inactive');
      const code = `CODE${String(codes.length + 1)}`;
      codes.push(code);
      return json({ code, expiresAt: new Date(Date.now() + 24 * 3600_000).toISOString() }, 201);
    };
  }
  const seen = serve({ ...replies, ...extra });
  return {
    seen,
    get people() {
      return people;
    },
    set people(next: PersonDetail[]) {
      people = next;
    },
  };
}

const xlsx = () =>
  new File([new Uint8Array([0x50, 0x4b, 0x03, 0x04, 0x01])], 'staff.xlsx', {
    type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
  });

async function chooseAndImport(label = 'Staff list', submit = 'Import', file = xlsx()) {
  await userEvent.upload(await screen.findByLabelText(label), file);
  await userEvent.click(screen.getByRole('button', { name: submit }));
}

function rowOf(staffId: string): HTMLElement {
  const row = screen.getByRole('cell', { name: staffId }).closest('tr');
  if (!row) throw new Error(`no row for ${staffId}`);
  return row;
}

describe('AC-05 importing a staff list (QA)', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-05/an import says what it did and the list then shows the imported people', async () => {
    const api = fakePeople([somchai], {
      'POST /api/v1/people/import': () => {
        api.people = [
          { ...somchai, name: 'Somchai J.' },
          { ...malee, id: uuid(40), secondaryUnitIds: [] },
        ];
        return json({ created: 1, updated: 1, unchanged: 0 });
      },
    });
    renderAt(<PeopleScreen />, '/admin/people');
    await screen.findByRole('cell', { name: 'N001' });
    expect(screen.queryByRole('cell', { name: 'N002' })).not.toBeInTheDocument();
    await chooseAndImport();
    expect(await screen.findByRole('status')).toHaveTextContent(
      'Imported: 1 new, 1 changed, 0 unchanged.',
    );
    await waitFor(() => {
      expect(rowOf('N002')).toHaveTextContent('N002MaleeNursing · PNMedicineActive');
    });
    expect(rowOf('N001')).toHaveTextContent('Somchai J.');
    const posts = api.seen.filter((r) => r.method === 'POST');
    expect(posts).toHaveLength(1);
    expect(posts[0]?.body).toEqual({ file: 'UEsDBAE=' });
  });

  it('AC-05/the import button waits for a file, and waits while the file is sent', async () => {
    const pending = deferred();
    fakePeople([somchai], { 'POST /api/v1/people/import': pending.reply });
    renderAt(<PeopleScreen />, '/admin/people');
    expect(await screen.findByRole('button', { name: 'Import' })).toBeDisabled();
    await chooseAndImport();
    expect(screen.getByRole('button', { name: 'Import' })).toBeDisabled();
    pending.answer(json({ created: 0, updated: 0, unchanged: 1 }));
    expect(await screen.findByRole('status')).toHaveTextContent(
      'Imported: 0 new, 0 changed, 1 unchanged.',
    );
    expect(screen.getByRole('button', { name: 'Import' })).toBeEnabled();
  });

  it('AC-05/every problem code and column is shown by line and column, in English', async () => {
    const problems = [
      { line: 2, column: 'staffId', code: 'staff_id_missing' },
      { line: 3, column: 'staffId', code: 'staff_id_invalid' },
      { line: 4, column: 'staffId', code: 'staff_id_repeated' },
      { line: 5, column: 'name', code: 'name_missing' },
      { line: 6, column: 'name', code: 'name_invalid' },
      { line: 7, column: 'track', code: 'track_unknown' },
      { line: 8, column: 'rank', code: 'rank_unknown' },
      { line: 9, column: 'homeUnit', code: 'unit_unknown' },
      { line: 10, column: 'homeUnit', code: 'unit_ambiguous' },
    ];
    const api = fakePeople([somchai], {
      'POST /api/v1/people/import': () =>
        apiError(422, 'import_invalid', { count: problems.length, problems }),
    });
    renderAt(<PeopleScreen />, '/admin/people');
    await chooseAndImport();
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'The list has 9 problems, so nothing was imported.',
    );
    const items = screen.getAllByRole('listitem').map((li) => li.textContent);
    expect(items).toEqual([
      'Line 2, staff ID: no staff ID',
      'Line 3, staff ID: not a staff ID',
      'Line 4, staff ID: this staff ID is on another line too',
      'Line 5, name: no name',
      'Line 6, name: the name has a character that cannot be used',
      'Line 7, track: no such track',
      'Line 8, rank: no such rank in this track',
      'Line 9, home unit: no such unit',
      'Line 10, home unit: more than one unit has this name; write its path, such as Medicine / Ward 5',
    ]);
    expect(screen.queryByText(/more\.$/)).not.toBeInTheDocument();
    expect(screen.queryByRole('status')).not.toBeInTheDocument();
    expect(rowOf('N001')).toBeInTheDocument();
    expect(api.people).toHaveLength(1);
  });

  it('AC-05/one problem is singular', async () => {
    fakePeople([somchai], {
      'POST /api/v1/people/import': () =>
        apiError(422, 'import_invalid', {
          count: 1,
          problems: [{ line: 2, column: 'rank', code: 'rank_unknown' }],
        }),
    });
    renderAt(<PeopleScreen />, '/admin/people');
    await chooseAndImport();
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'The list has 1 problem, so nothing was imported.',
    );
  });

  it('AC-05/problems in Thai: refusal, line, column and text', async () => {
    setLanguage('th');
    fakePeople([somchai], {
      'POST /api/v1/people/import': () =>
        apiError(422, 'import_invalid', {
          count: 2,
          problems: [
            { line: 3, column: 'homeUnit', code: 'unit_unknown' },
            { line: 4, column: 'staffId', code: 'staff_id_repeated' },
          ],
        }),
    });
    renderAt(<PeopleScreen />, '/admin/people');
    await chooseAndImport('รายชื่อบุคลากร', 'นำเข้า');
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'รายชื่อมีปัญหา 2 รายการ จึงยังไม่ได้นำเข้า',
    );
    expect(screen.getByText('บรรทัด 3, หน่วยงานหลัก: ไม่พบหน่วยงานนี้')).toBeInTheDocument();
    expect(
      screen.getByText('บรรทัด 4, รหัสพนักงาน: รหัสพนักงานนี้อยู่ในบรรทัดอื่นด้วย'),
    ).toBeInTheDocument();
  });

  it('AC-05/past 200 problems: all 200 the API sends are listed, then how many more', async () => {
    const problems = Array.from({ length: 200 }, (_, i) => ({
      line: i + 2,
      column: 'name',
      code: 'name_missing',
    }));
    fakePeople([somchai], {
      'POST /api/v1/people/import': () => apiError(422, 'import_invalid', { count: 437, problems }),
    });
    renderAt(<PeopleScreen />, '/admin/people');
    await chooseAndImport();
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'The list has 437 problems, so nothing was imported.',
    );
    const items = screen.getAllByRole('listitem');
    expect(items).toHaveLength(200);
    expect(items[0]).toHaveTextContent('Line 2, name: no name');
    expect(items[199]).toHaveTextContent('Line 201, name: no name');
    expect(screen.getByText('…and 237 more.')).toBeInTheDocument();
  });

  it('AC-05/exactly 200 problems: all listed, no "more" line', async () => {
    const problems = Array.from({ length: 200 }, (_, i) => ({
      line: i + 2,
      column: 'track',
      code: 'track_unknown',
    }));
    fakePeople([somchai], {
      'POST /api/v1/people/import': () => apiError(422, 'import_invalid', { count: 200, problems }),
    });
    renderAt(<PeopleScreen />, '/admin/people');
    await chooseAndImport();
    await screen.findByRole('alert');
    expect(screen.getAllByRole('listitem')).toHaveLength(200);
    expect(screen.queryByText(/more\.$/)).not.toBeInTheDocument();
  });

  it('AC-05/more problems in Thai', async () => {
    setLanguage('th');
    fakePeople([somchai], {
      'POST /api/v1/people/import': () =>
        apiError(422, 'import_invalid', {
          count: 201,
          problems: [{ line: 2, column: 'name', code: 'name_missing' }],
        }),
    });
    renderAt(<PeopleScreen />, '/admin/people');
    await chooseAndImport('รายชื่อบุคลากร', 'นำเข้า');
    await screen.findByRole('alert');
    expect(screen.getByText('…และอีก 200 รายการ')).toBeInTheDocument();
  });

  const refusals: [string, Record<string, unknown> | undefined, string, string][] = [
    [
      'import_unreadable',
      undefined,
      'This file cannot be read. Save it as an Excel .xlsx file and try again.',
      'อ่านไฟล์นี้ไม่ได้ โปรดบันทึกเป็นไฟล์ Excel .xlsx แล้วลองใหม่',
    ],
    ['import_empty', undefined, 'The list has no people.', 'รายชื่อไม่มีบุคลากร'],
    [
      'import_too_large',
      { max: 5000 },
      'A list has at most 5000 people.',
      'รายชื่อหนึ่งไฟล์มีได้ไม่เกิน 5000 คน',
    ],
    ['payload_too_large', undefined, 'What was sent is too large.', 'ข้อมูลที่ส่งมีขนาดใหญ่เกินไป'],
  ];
  for (const [code, params, en, th] of refusals) {
    it(`AC-05/${code} is shown in English and Thai, with no problem list`, async () => {
      fakePeople([somchai], {
        'POST /api/v1/people/import': () =>
          apiError(code === 'payload_too_large' ? 413 : 422, code, params),
      });
      const { unmount } = renderAt(<PeopleScreen />, '/admin/people');
      await chooseAndImport();
      const alert = await screen.findByRole('alert');
      expect(alert).toHaveTextContent(en);
      expect(alert).not.toHaveTextContent('Something went wrong');
      expect(screen.queryAllByRole('listitem')).toHaveLength(0);
      unmount();
      setLanguage('th');
      renderAt(<PeopleScreen />, '/admin/people');
      await chooseAndImport('รายชื่อบุคลากร', 'นำเข้า');
      expect(await screen.findByRole('alert')).toHaveTextContent(th);
    });
  }

  it('AC-05/a problem list clears when a corrected list imports', async () => {
    let first = true;
    fakePeople([somchai], {
      'POST /api/v1/people/import': () => {
        if (first) {
          first = false;
          return apiError(422, 'import_invalid', {
            count: 1,
            problems: [{ line: 2, column: 'rank', code: 'rank_unknown' }],
          });
        }
        return json({ created: 0, updated: 1, unchanged: 0 });
      },
    });
    renderAt(<PeopleScreen />, '/admin/people');
    await chooseAndImport();
    expect(await screen.findByText('Line 2, rank: no such rank in this track')).toBeVisible();
    await chooseAndImport();
    expect(await screen.findByRole('status')).toHaveTextContent('1 changed');
    expect(screen.queryByText('Line 2, rank: no such rank in this track')).not.toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('AC-05/a file at the limit is sent; one byte over is refused before sending, in both languages', async () => {
    const api = fakePeople([somchai], {
      'POST /api/v1/people/import': () => json({ created: 0, updated: 0, unchanged: 1 }),
    });
    const { unmount } = renderAt(<PeopleScreen />, '/admin/people');
    const input = await screen.findByLabelText('Staff list');
    await userEvent.upload(input, new File([new Uint8Array(maxImportFileBytes + 1)], 'big.xlsx'));
    expect(screen.getByText('This file is too large: a staff list is at most 3 MB.')).toBeVisible();
    expect(screen.getByRole('button', { name: 'Import' })).toBeDisabled();
    // Submitting the form some other way still sends nothing.
    const form = input.closest('form');
    if (!form) throw new Error('no form');
    form.requestSubmit();
    await new Promise((r) => setTimeout(r, 50));
    expect(api.seen.filter((r) => r.method === 'POST')).toHaveLength(0);

    await userEvent.upload(input, new File([new Uint8Array(maxImportFileBytes)], 'edge.xlsx'));
    expect(screen.queryByText(/too large/)).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Import' }));
    expect(await screen.findByRole('status')).toHaveTextContent('1 unchanged');
    expect(api.seen.filter((r) => r.method === 'POST')).toHaveLength(1);
    unmount();

    setLanguage('th');
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.upload(
      await screen.findByLabelText('รายชื่อบุคลากร'),
      new File([new Uint8Array(maxImportFileBytes + 1)], 'big.xlsx'),
    );
    expect(screen.getByText('ไฟล์นี้ใหญ่เกินไป รายชื่อบุคลากรมีขนาดได้ไม่เกิน 3 MB')).toBeVisible();
    expect(screen.getByRole('button', { name: 'นำเข้า' })).toBeDisabled();
  });

  it('AC-05/the file picker takes .xlsx files', async () => {
    fakePeople([somchai]);
    renderAt(<PeopleScreen />, '/admin/people');
    expect(await screen.findByLabelText('Staff list')).toHaveAttribute(
      'accept',
      expect.stringContaining('.xlsx'),
    );
  });
});

describe('AC-05 listing and managing people (QA)', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-05/the list waits for the API, then shows each person with rank, home unit and status', async () => {
    const pending = deferred();
    fakePeople([], {
      'GET /api/v1/people': pending.reply,
    });
    renderAt(<PeopleScreen />, '/admin/people');
    expect(await screen.findByText('Loading…')).toBeInTheDocument();
    pending.answer(json({ people: [somchai, { ...malee, active: false }] }));
    await waitFor(() => {
      expect(rowOf('N002')).toHaveTextContent('N002MaleeNursing · PNMedicineSwitched off');
    });
    expect(rowOf('N001')).toHaveTextContent('N001สมชาย ใจดีNursing · RNWard 5Active');
    expect(screen.queryByText('Loading…')).not.toBeInTheDocument();
  });

  it('AC-05/the list in Thai', async () => {
    setLanguage('th');
    fakePeople([somchai, { ...malee, active: false }]);
    renderAt(<PeopleScreen />, '/admin/people');
    await screen.findByRole('cell', { name: 'N001' });
    expect(screen.getAllByRole('columnheader').map((h) => h.textContent)).toEqual([
      'รหัสพนักงาน',
      'ชื่อ',
      'สายงานและระดับ',
      'หน่วยงานหลัก',
      'สถานะ',
      'การดำเนินการ',
    ]);
    await waitFor(() => {
      expect(rowOf('N001')).toHaveTextContent('ใช้งาน');
    });
    expect(rowOf('N002')).toHaveTextContent('ปิดการใช้งาน');
    expect(
      within(rowOf('N002')).getByRole('button', { name: 'เปิดการใช้งาน Malee' }),
    ).toBeInTheDocument();
    expect(
      within(rowOf('N001')).getByRole('button', { name: 'ปิดการใช้งาน สมชาย ใจดี' }),
    ).toBeInTheDocument();
  });

  it('AC-05/a list the API refuses says so', async () => {
    fakePeople([], { 'GET /api/v1/people': () => apiError(403, 'forbidden') });
    renderAt(<PeopleScreen />, '/admin/people');
    expect(await screen.findByRole('alert')).toHaveTextContent('You are not allowed to do this.');
  });

  it('AC-05/switching off then on shows the new status each time, only for that person', async () => {
    const api = fakePeople([somchai, malee]);
    renderAt(<PeopleScreen />, '/admin/people');
    await screen.findByRole('cell', { name: 'N001' });
    await waitFor(() => {
      expect(rowOf('N001')).toHaveTextContent('Active');
    });
    await userEvent.click(
      within(rowOf('N001')).getByRole('button', { name: 'Switch off สมชาย ใจดี' }),
    );
    await waitFor(() => {
      expect(rowOf('N001')).toHaveTextContent('Switched off');
    });
    expect(rowOf('N002')).toHaveTextContent('Active');
    await userEvent.click(
      within(rowOf('N001')).getByRole('button', { name: 'Switch on สมชาย ใจดี' }),
    );
    await waitFor(() => {
      expect(rowOf('N001')).toHaveTextContent('Active');
    });
    expect(api.people.find((p) => p.id === somchai.id)?.active).toBe(true);
    expect(api.seen.filter((r) => r.method === 'PUT').map((r) => r.body)).toEqual([
      { active: false },
      { active: true },
    ]);
  });

  it('AC-05/the switch buttons wait while a switch is sent', async () => {
    const pending = deferred();
    fakePeople([somchai, malee], {
      [`PUT /api/v1/people/${somchai.id}/active`]: pending.reply,
    });
    renderAt(<PeopleScreen />, '/admin/people');
    await screen.findByRole('cell', { name: 'N001' });
    const off = within(rowOf('N001')).getByRole('button', { name: 'Switch off สมชาย ใจดี' });
    await userEvent.click(off);
    expect(off).toBeDisabled();
    expect(within(rowOf('N002')).getByRole('button', { name: 'Switch off Malee' })).toBeDisabled();
    pending.answer(json({ ...somchai, active: false }));
    await waitFor(() => {
      expect(off).toBeEnabled();
    });
  });

  it('AC-05/the last Org Admin refusal is shown in Thai', async () => {
    setLanguage('th');
    fakePeople([somchai], {
      [`PUT /api/v1/people/${somchai.id}/active`]: () => apiError(409, 'last_org_admin'),
    });
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.click(await screen.findByRole('button', { name: 'ปิดการใช้งาน สมชาย ใจดี' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'ผู้ดูแลองค์กรคนสุดท้ายถูกปิดการใช้งานหรือนำบทบาทออกไม่ได้',
    );
    expect(rowOf('N001')).toHaveTextContent('ใช้งาน');
  });

  it('AC-05/a one-time code is shown once, a new one each time, and the invite waits while sent', async () => {
    const pending = deferred();
    let calls = 0;
    fakePeople([somchai], {
      [`POST /api/v1/people/${somchai.id}/invite`]: () => {
        calls += 1;
        if (calls === 1) return pending.reply();
        return json(
          { code: 'SECOND-22', expiresAt: new Date(Date.now() + 24 * 3600_000).toISOString() },
          201,
        );
      },
    });
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.click(
      await screen.findByRole('button', { name: 'Units and invite for สมชาย ใจดี' }),
    );
    const give = screen.getByRole('button', { name: 'Give a one-time code' });
    await userEvent.click(give);
    expect(give).toBeDisabled();
    pending.answer(
      json(
        { code: 'FIRST-11', expiresAt: new Date(Date.now() + 24 * 3600_000).toISOString() },
        201,
      ),
    );
    const status = await screen.findByRole('status');
    expect(status).toHaveTextContent('One-time code: FIRST-11, valid until');
    expect(status).toHaveTextContent('It is shown only now.');
    await userEvent.click(give);
    await waitFor(() => {
      expect(screen.getByRole('status')).toHaveTextContent('SECOND-22');
    });
    expect(screen.queryByText(/FIRST-11/)).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Close' }));
    expect(screen.queryByText(/SECOND-22/)).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Units and invite for สมชาย ใจดี' }));
    expect(screen.queryByText(/SECOND-22/)).not.toBeInTheDocument();
  });

  it('AC-05/the one-time code in Thai', async () => {
    setLanguage('th');
    fakePeople([somchai]);
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.click(
      await screen.findByRole('button', { name: 'หน่วยงานและคำเชิญของ สมชาย ใจดี' }),
    );
    await userEvent.click(screen.getByRole('button', { name: 'ออกรหัสครั้งเดียว' }));
    const status = await screen.findByRole('status');
    expect(status).toHaveTextContent('รหัสครั้งเดียว: CODE1 ใช้ได้ถึง');
    expect(status).toHaveTextContent('รหัสนี้แสดงเพียงครั้งนี้เท่านั้น');
  });

  it('AC-05/an invite refused by the API is shown', async () => {
    fakePeople([somchai], {
      [`POST /api/v1/people/${somchai.id}/invite`]: () => apiError(403, 'forbidden'),
    });
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.click(
      await screen.findByRole('button', { name: 'Units and invite for สมชาย ใจดี' }),
    );
    await userEvent.click(screen.getByRole('button', { name: 'Give a one-time code' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('You are not allowed to do this.');
    expect(screen.queryByRole('status')).not.toBeInTheDocument();
  });

  it('AC-05/adding and removing another unit updates the panel and the add form resets', async () => {
    const api = fakePeople([somchai]);
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.click(
      await screen.findByRole('button', { name: 'Units and invite for สมชาย ใจดี' }),
    );
    expect(screen.getByText('No other units.')).toBeInTheDocument();
    const add = screen.getByRole('button', { name: 'Add unit' });
    expect(add).toBeDisabled();
    await userEvent.selectOptions(screen.getByLabelText('Add a unit'), medicine.id);
    await userEvent.click(add);
    expect(await screen.findByRole('button', { name: 'Remove Medicine' })).toBeInTheDocument();
    expect(screen.queryByText('No other units.')).not.toBeInTheDocument();
    expect(screen.getByLabelText('Add a unit')).toHaveValue('');
    expect(add).toBeDisabled();
    await userEvent.selectOptions(screen.getByLabelText('Add a unit'), root.id);
    await userEvent.click(add);
    expect(await screen.findByRole('button', { name: 'Remove Wattana' })).toBeInTheDocument();
    expect(api.people[0]?.secondaryUnitIds).toEqual([medicine.id, root.id]);

    await userEvent.click(screen.getByRole('button', { name: 'Remove Medicine' }));
    await waitFor(() => {
      expect(screen.queryByRole('button', { name: 'Remove Medicine' })).not.toBeInTheDocument();
    });
    expect(screen.getByRole('button', { name: 'Remove Wattana' })).toBeInTheDocument();
    expect(api.people[0]?.secondaryUnitIds).toEqual([root.id]);
    // The home unit is never offered for removal.
    expect(screen.queryByRole('button', { name: 'Remove Ward 5' })).not.toBeInTheDocument();
  });

  it('AC-05/the unit buttons wait while a change is sent', async () => {
    const adding = deferred();
    const removing = deferred();
    fakePeople([malee], {
      [`POST /api/v1/people/${malee.id}/memberships`]: adding.reply,
      [`DELETE /api/v1/people/${malee.id}/memberships/${ward.id}`]: removing.reply,
    });
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.click(
      await screen.findByRole('button', { name: 'Units and invite for Malee' }),
    );
    const remove = await screen.findByRole('button', { name: 'Remove Ward 5' });
    await userEvent.click(remove);
    expect(remove).toBeDisabled();
    removing.answer(json({ ...malee, secondaryUnitIds: [] }));
    await waitFor(() => {
      expect(remove).toBeEnabled();
    });
    await userEvent.selectOptions(screen.getByLabelText('Add a unit'), root.id);
    const add = screen.getByRole('button', { name: 'Add unit' });
    await userEvent.click(add);
    expect(add).toBeDisabled();
    adding.answer(json({ ...malee, secondaryUnitIds: [ward.id, root.id] }));
    await waitFor(() => {
      expect(screen.getByLabelText('Add a unit')).toHaveValue('');
    });
  });

  it('AC-05/adding a unit the person is already in is refused, in English and Thai', async () => {
    fakePeople([malee]);
    const { unmount } = renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.click(
      await screen.findByRole('button', { name: 'Units and invite for Malee' }),
    );
    await userEvent.selectOptions(screen.getByLabelText('Add a unit'), ward.id);
    await userEvent.click(screen.getByRole('button', { name: 'Add unit' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'The person is already in this unit.',
    );
    unmount();
    setLanguage('th');
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.click(
      await screen.findByRole('button', { name: 'หน่วยงานและคำเชิญของ Malee' }),
    );
    await userEvent.selectOptions(screen.getByLabelText('เพิ่มหน่วยงาน'), ward.id);
    await userEvent.click(screen.getByRole('button', { name: 'เพิ่มหน่วยงานนี้' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('บุคลากรอยู่ในหน่วยงานนี้แล้ว');
  });

  it('AC-05/a unit the admin may not manage is refused, in English and Thai', async () => {
    fakePeople([somchai], {
      [`POST /api/v1/people/${somchai.id}/memberships`]: () => apiError(403, 'forbidden'),
    });
    const { unmount } = renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.click(
      await screen.findByRole('button', { name: 'Units and invite for สมชาย ใจดี' }),
    );
    await userEvent.selectOptions(screen.getByLabelText('Add a unit'), root.id);
    await userEvent.click(screen.getByRole('button', { name: 'Add unit' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('You are not allowed to do this.');
    unmount();
    setLanguage('th');
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.click(
      await screen.findByRole('button', { name: 'หน่วยงานและคำเชิญของ สมชาย ใจดี' }),
    );
    await userEvent.selectOptions(screen.getByLabelText('เพิ่มหน่วยงาน'), root.id);
    await userEvent.click(screen.getByRole('button', { name: 'เพิ่มหน่วยงานนี้' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('คุณไม่มีสิทธิ์ทำรายการนี้');
  });

  it('AC-05/switching a person off while their panel is open takes the invite away', async () => {
    fakePeople([somchai]);
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.click(
      await screen.findByRole('button', { name: 'Units and invite for สมชาย ใจดี' }),
    );
    expect(screen.getByRole('button', { name: 'Give a one-time code' })).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Switch off สมชาย ใจดี' }));
    expect(
      await screen.findByText('Switch สมชาย ใจดี on to give them a one-time code.'),
    ).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Give a one-time code' })).not.toBeInTheDocument();
  });
});
