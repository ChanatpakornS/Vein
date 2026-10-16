import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { ShiftType, Track, Unit } from '@/lib/api/types';
import { setLanguage } from '@/lib/i18n';
import { morning, nursing, root, units as fixtureUnits, ward } from '@/test/admin';
import { apiError, json, type Reply } from '@/test/fetch';
import { renderAt } from '@/test/render';
import { serve } from '@/test/session';
import { ShiftTypesScreen } from './ShiftTypesScreen';
import { TracksScreen } from './TracksScreen';
import { UnitsScreen } from './UnitsScreen';

// QA acceptance tests for AC-01 to AC-04 as VEIN-037 scopes them: the unit
// tree, trading boundaries, tracks with ordered ranks and shift types are
// built and edited through the screens. Each test drives a screen against a
// fake API that keeps state and applies the server's refusals, so what the
// admin sees after a change is what the API then holds.

const uuid = (n: number) => `00000000-0000-4000-8000-${String(n).padStart(12, '0')}`;

// depthFirst orders a tree as the API lists it: the root, then each unit
// followed by its own units.
function depthFirst(all: Unit[]): Unit[] {
  const out: Unit[] = [];
  const visit = (parent: string | undefined) => {
    for (const u of all.filter((x) => x.parentId === parent)) {
      out.push(u);
      visit(u.id);
    }
  };
  visit(undefined);
  return out;
}

// fakeTree is the API's unit tree with its rules: a name is unique under a
// parent, the root is always a boundary and cannot move, and no unit moves
// under itself or one of its own units.
function fakeTree(initial: Unit[] = fixtureUnits) {
  let tree = initial.map((u) => ({ ...u }));
  let next = 100;
  const below = (id: string, maybe: string): boolean => {
    for (let at: string | undefined = maybe; at;) {
      if (at === id) return true;
      at = tree.find((u) => u.id === at)?.parentId;
    }
    return false;
  };
  const replies: Record<string, Reply> = {
    'GET /api/v1/units': () => json(depthFirst(tree)),
    'POST /api/v1/units': async (r) => {
      const body = (await r.json()) as { parentId: string; name: string };
      if (!body.name.trim()) return apiError(422, 'name_required');
      if (tree.some((u) => u.parentId === body.parentId && u.name === body.name)) {
        return apiError(409, 'unit_name_taken');
      }
      const u: Unit = {
        id: uuid(next++),
        parentId: body.parentId,
        name: body.name,
        boundary: false,
      };
      tree.push(u);
      return json(u, 201);
    },
  };
  const patch: (id: string) => Reply = (id) => async (r) => {
    const body = (await r.json()) as { name?: string; parentId?: string; boundary?: boolean };
    const before = tree.find((u) => u.id === id);
    if (!before) return apiError(404, 'not_found');
    if (body.parentId !== undefined) {
      if (before.parentId === undefined) return apiError(409, 'move_root');
      if (below(id, body.parentId)) return apiError(409, 'move_cycle');
    }
    if (body.boundary === false && before.parentId === undefined) {
      return apiError(409, 'root_boundary');
    }
    const after = { ...before, ...body };
    if (tree.some((u) => u.id !== id && u.parentId === after.parentId && u.name === after.name)) {
      return apiError(409, 'unit_name_taken');
    }
    tree = tree.map((u) => (u.id === id ? after : u));
    return json(after);
  };
  return {
    replies: () => {
      const all: Record<string, Reply> = { ...replies };
      for (const u of tree) all[`PATCH /api/v1/units/${u.id}`] = patch(u.id);
      for (let n = 100; n < 110; n++) all[`PATCH /api/v1/units/${uuid(n)}`] = patch(uuid(n));
      return all;
    },
    tree: () => depthFirst(tree),
  };
}

// deferred is a reply the test answers when it chooses, to see the screen
// while a request is in flight.
function deferred() {
  let answer: (r: Response) => void = () => undefined;
  const reply: Reply = () =>
    new Promise<Response>((resolve) => {
      answer = resolve;
    });
  return {
    reply,
    answer: (r: Response) => {
      answer(r);
    },
  };
}

function treeRows(): string[] {
  return screen.getAllByRole('listitem').map((li) => li.textContent);
}

function formTitled(name: string): HTMLFormElement {
  const form = screen.getByRole('heading', { name }).closest('form');
  if (!form) throw new Error(`no form "${name}"`);
  return form;
}

describe('AC-01 unit tree through the screen (QA)', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-01/adds units at any depth, each under the parent picked, and shows them in the tree', async () => {
    const api = fakeTree();
    const seen = serve(api.replies());
    renderAt(<UnitsScreen />, '/admin/units');
    await screen.findByRole('button', { name: 'Edit Ward 5' });
    for (const [name, parent] of [
      ['Bay A', 'Ward 5'],
      ['Bed 1', 'Bay A'],
      ['Cot 1', 'Bed 1'],
    ] as const) {
      const form = formTitled('Add a unit');
      await userEvent.type(within(form).getByLabelText('Name'), name);
      const parentOption = within(within(form).getByLabelText('Under')).getByRole('option', {
        name: new RegExp(`${parent}$`),
      });
      await userEvent.selectOptions(within(form).getByLabelText('Under'), parentOption);
      await userEvent.click(within(form).getByRole('button', { name: 'Add unit' }));
      await screen.findByRole('button', { name: `Edit ${name}` });
      expect(within(form).getByLabelText('Name')).toHaveValue('');
    }
    expect(treeRows()).toEqual([
      'WattanaTrading boundaryEdit Wattana',
      '— MedicineTrading boundaryEdit Medicine',
      '— — Ward 5Edit Ward 5',
      '— — — Bay AEdit Bay A',
      '— — — — Bed 1Edit Bed 1',
      '— — — — — Cot 1Edit Cot 1',
    ]);
    expect(seen.filter((r) => r.method === 'POST').map((r) => r.body)).toEqual([
      { parentId: ward.id, name: 'Bay A' },
      { parentId: uuid(100), name: 'Bed 1' },
      { parentId: uuid(101), name: 'Cot 1' },
    ]);
    // The organisation is the root; every other unit has exactly one parent.
    const tree = api.tree();
    expect(tree.filter((u) => u.parentId === undefined)).toEqual([root]);
    for (const u of tree.slice(1)) {
      expect(tree.filter((p) => p.id === u.parentId)).toHaveLength(1);
    }
  });

  it('AC-01/the add form offers the organisation first as the parent, and every unit to put under', async () => {
    serve(fakeTree().replies());
    renderAt(<UnitsScreen />, '/admin/units');
    await screen.findByRole('button', { name: 'Edit Ward 5' });
    const parent = within(formTitled('Add a unit')).getByLabelText('Under');
    expect(parent).toHaveValue(root.id);
    expect(
      within(parent)
        .getAllByRole('option')
        .map((o) => o.textContent.trim()),
    ).toEqual(['Wattana', 'Medicine', 'Ward 5']);
  });

  it('AC-01/renames a unit, sending only the name, and the tree shows the new name', async () => {
    const seen = serve(fakeTree().replies());
    renderAt(<UnitsScreen />, '/admin/units');
    await userEvent.click(await screen.findByRole('button', { name: 'Edit Medicine' }));
    const form = formTitled('Edit Medicine');
    await userEvent.clear(within(form).getByLabelText('Name'));
    await userEvent.type(within(form).getByLabelText('Name'), 'Internal Medicine');
    await userEvent.click(within(form).getByRole('button', { name: 'Save' }));
    await screen.findByRole('button', { name: 'Edit Internal Medicine' });
    expect(screen.queryByRole('heading', { name: 'Edit Medicine' })).not.toBeInTheDocument();
    expect(seen.filter((r) => r.method === 'PATCH')).toEqual([
      { method: 'PATCH', path: `/api/v1/units/${uuid(2)}`, body: { name: 'Internal Medicine' } },
    ]);
    expect(treeRows()[2]).toBe('— — Ward 5Edit Ward 5');
  });

  it('AC-01/moves a unit with its subtree to another parent', async () => {
    const icu: Unit = { id: uuid(4), parentId: root.id, name: 'ICU', boundary: false };
    const seen = serve(fakeTree([...fixtureUnits, icu]).replies());
    renderAt(<UnitsScreen />, '/admin/units');
    await userEvent.click(await screen.findByRole('button', { name: 'Edit Medicine' }));
    const form = formTitled('Edit Medicine');
    await userEvent.selectOptions(within(form).getByLabelText('Under'), icu.id);
    await userEvent.click(within(form).getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(treeRows()).toEqual([
        'WattanaTrading boundaryEdit Wattana',
        '— ICUEdit ICU',
        '— — MedicineTrading boundaryEdit Medicine',
        '— — — Ward 5Edit Ward 5',
      ]);
    });
    expect(seen.filter((r) => r.method === 'PATCH').map((r) => r.body)).toEqual([
      { parentId: icu.id },
    ]);
  });

  it('AC-01/a unit is not offered as its own parent; a move under one of its own units is refused and the tree is unchanged', async () => {
    serve(fakeTree().replies());
    renderAt(<UnitsScreen />, '/admin/units');
    await userEvent.click(await screen.findByRole('button', { name: 'Edit Medicine' }));
    const form = formTitled('Edit Medicine');
    const parent = within(form).getByLabelText('Under');
    expect(
      within(parent)
        .getAllByRole('option')
        .map((o) => o.textContent.trim()),
    ).not.toContain('Medicine');
    await userEvent.selectOptions(parent, ward.id);
    await userEvent.click(within(form).getByRole('button', { name: 'Save' }));
    expect(await within(form).findByRole('alert')).toHaveTextContent(
      'A unit cannot move under itself or one of its own units.',
    );
    expect(treeRows()).toEqual([
      'WattanaTrading boundaryEdit Wattana',
      '— MedicineTrading boundaryEdit Medicine',
      '— — Ward 5Edit Ward 5',
    ]);
    // The form stays open with the admin's choice, to correct it.
    expect(within(form).getByLabelText('Under')).toHaveValue(ward.id);
  });

  it('AC-01/the organisation has no parent to pick; it can be renamed', async () => {
    const seen = serve(fakeTree().replies());
    renderAt(<UnitsScreen />, '/admin/units');
    await userEvent.click(await screen.findByRole('button', { name: 'Edit Wattana' }));
    const form = formTitled('Edit Wattana');
    expect(within(form).queryByLabelText('Under')).not.toBeInTheDocument();
    await userEvent.clear(within(form).getByLabelText('Name'));
    await userEvent.type(within(form).getByLabelText('Name'), 'Wattana Hospital');
    await userEvent.click(within(form).getByRole('button', { name: 'Save' }));
    await screen.findByRole('button', { name: 'Edit Wattana Hospital' });
    expect(seen.filter((r) => r.method === 'PATCH').map((r) => r.body)).toEqual([
      { name: 'Wattana Hospital' },
    ]);
  });

  it('AC-01/saving with nothing changed sends nothing and closes the form', async () => {
    const seen = serve(fakeTree().replies());
    renderAt(<UnitsScreen />, '/admin/units');
    await userEvent.click(await screen.findByRole('button', { name: 'Edit Ward 5' }));
    await userEvent.click(within(formTitled('Edit Ward 5')).getByRole('button', { name: 'Save' }));
    expect(screen.queryByRole('heading', { name: 'Edit Ward 5' })).not.toBeInTheDocument();
    expect(seen.filter((r) => r.method !== 'GET')).toEqual([]);
  });

  it('AC-01/says why a name is refused, on add and on rename', async () => {
    serve(fakeTree().replies());
    renderAt(<UnitsScreen />, '/admin/units');
    await screen.findByRole('button', { name: 'Edit Ward 5' });
    const add = formTitled('Add a unit');
    await userEvent.type(within(add).getByLabelText('Name'), 'Medicine');
    await userEvent.click(within(add).getByRole('button', { name: 'Add unit' }));
    expect(await within(add).findByRole('alert')).toHaveTextContent(
      'Another unit under the same parent has this name.',
    );
    expect(within(add).getByLabelText('Name')).toHaveValue('Medicine');
    await userEvent.clear(within(add).getByLabelText('Name'));
    await userEvent.type(within(add).getByLabelText('Name'), '   ');
    await userEvent.click(within(add).getByRole('button', { name: 'Add unit' }));
    expect(await within(add).findByRole('alert')).toHaveTextContent('Please enter a name.');

    await userEvent.click(screen.getByRole('button', { name: 'Edit Ward 5' }));
    const edit = formTitled('Edit Ward 5');
    await userEvent.selectOptions(within(edit).getByLabelText('Under'), root.id);
    await userEvent.clear(within(edit).getByLabelText('Name'));
    await userEvent.type(within(edit).getByLabelText('Name'), 'Medicine');
    await userEvent.click(within(edit).getByRole('button', { name: 'Save' }));
    expect(await within(edit).findByRole('alert')).toHaveTextContent(
      'Another unit under the same parent has this name.',
    );
  });

  it('AC-01/while a unit is being added or saved, its button cannot be pressed again', async () => {
    const adding = deferred();
    const saving = deferred();
    const api = fakeTree();
    const seen = serve({
      ...api.replies(),
      'POST /api/v1/units': adding.reply,
      [`PATCH /api/v1/units/${ward.id}`]: saving.reply,
    });
    renderAt(<UnitsScreen />, '/admin/units');
    await screen.findByRole('button', { name: 'Edit Ward 5' });
    const add = formTitled('Add a unit');
    await userEvent.type(within(add).getByLabelText('Name'), 'ICU');
    await userEvent.click(within(add).getByRole('button', { name: 'Add unit' }));
    await waitFor(() => {
      expect(within(add).getByRole('button', { name: 'Add unit' })).toBeDisabled();
    });
    await userEvent.click(within(add).getByRole('button', { name: 'Add unit' }));
    adding.answer(json({ id: uuid(4), parentId: root.id, name: 'ICU', boundary: false }, 201));
    await waitFor(() => {
      expect(within(add).getByRole('button', { name: 'Add unit' })).toBeEnabled();
    });
    expect(seen.filter((r) => r.method === 'POST')).toHaveLength(1);

    await userEvent.click(screen.getByRole('button', { name: 'Edit Ward 5' }));
    const edit = formTitled('Edit Ward 5');
    await userEvent.click(within(edit).getByRole('checkbox'));
    await userEvent.click(within(edit).getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(within(edit).getByRole('button', { name: 'Save' })).toBeDisabled();
    });
    saving.answer(apiError(403, 'forbidden'));
    expect(await within(edit).findByRole('alert')).toHaveTextContent(
      'You are not allowed to do this.',
    );
    expect(within(edit).getByRole('button', { name: 'Save' })).toBeEnabled();
  });

  it('AC-01/says why the tree cannot be read, and offers no add form', async () => {
    serve({ 'GET /api/v1/units': () => apiError(403, 'forbidden') });
    renderAt(<UnitsScreen />, '/admin/units');
    expect(await screen.findByRole('alert')).toHaveTextContent('You are not allowed to do this.');
    expect(screen.queryByRole('heading', { name: 'Add a unit' })).not.toBeInTheDocument();
    expect(screen.queryByText('Loading…')).not.toBeInTheDocument();
  });

  it('AC-01/in Thai: the tree, the forms and a refusal', async () => {
    setLanguage('th');
    serve(fakeTree().replies());
    renderAt(<UnitsScreen />, '/admin/units');
    expect(await screen.findByRole('heading', { name: 'โครงสร้างหน่วยงาน' })).toBeInTheDocument();
    await screen.findByRole('button', { name: 'แก้ไข Ward 5' });
    expect(treeRows()[0]).toBe('Wattanaขอบเขตการแลกเวรแก้ไข Wattana');
    await userEvent.click(screen.getByRole('button', { name: 'แก้ไข Medicine' }));
    const edit = formTitled('แก้ไข Medicine');
    await userEvent.selectOptions(within(edit).getByLabelText('อยู่ภายใต้'), ward.id);
    await userEvent.click(within(edit).getByRole('button', { name: 'บันทึก' }));
    expect(await within(edit).findByRole('alert')).toHaveTextContent(
      'ย้ายหน่วยงานไปอยู่ใต้ตัวเองหรือหน่วยย่อยของตัวเองไม่ได้',
    );
    expect(within(edit).getByRole('button', { name: 'ยกเลิก' })).toBeInTheDocument();
    const add = formTitled('เพิ่มหน่วยงาน');
    expect(within(add).getByLabelText('ชื่อ')).toBeInTheDocument();
    expect(within(add).getByRole('button', { name: 'เพิ่มหน่วยงาน' })).toBeInTheDocument();
  });
});

describe('AC-02 trading boundary through the screen (QA)', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-02/marks and unmarks a unit as a boundary, sending only the boundary, and the tree shows it', async () => {
    const seen = serve(fakeTree().replies());
    renderAt(<UnitsScreen />, '/admin/units');
    await userEvent.click(await screen.findByRole('button', { name: 'Edit Medicine' }));
    const box = within(formTitled('Edit Medicine')).getByRole('checkbox', {
      name: 'Trading boundary: staff trade only within it',
    });
    expect(box).toBeChecked();
    expect(box).toBeEnabled();
    await userEvent.click(box);
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(treeRows()[1]).toBe('— MedicineEdit Medicine');
    });
    await userEvent.click(screen.getByRole('button', { name: 'Edit Ward 5' }));
    await userEvent.click(within(formTitled('Edit Ward 5')).getByRole('checkbox'));
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(treeRows()[2]).toBe('— — Ward 5Trading boundaryEdit Ward 5');
    });
    expect(seen.filter((r) => r.method === 'PATCH')).toEqual([
      { method: 'PATCH', path: `/api/v1/units/${uuid(2)}`, body: { boundary: false } },
      { method: 'PATCH', path: `/api/v1/units/${ward.id}`, body: { boundary: true } },
    ]);
  });

  it('AC-02/the root is always a boundary: shown, ticked and not changeable, and a rename sends no boundary', async () => {
    const seen = serve(fakeTree().replies());
    renderAt(<UnitsScreen />, '/admin/units');
    await screen.findByRole('button', { name: 'Edit Wattana' });
    expect(treeRows()[0]).toContain('Trading boundary');
    await userEvent.click(screen.getByRole('button', { name: 'Edit Wattana' }));
    const form = formTitled('Edit Wattana');
    const box = within(form).getByRole('checkbox');
    expect(box).toBeChecked();
    expect(box).toBeDisabled();
    await userEvent.click(box);
    expect(box).toBeChecked();
    await userEvent.type(within(form).getByLabelText('Name'), ' Hospital');
    await userEvent.click(within(form).getByRole('button', { name: 'Save' }));
    await screen.findByRole('button', { name: 'Edit Wattana Hospital' });
    expect(seen.filter((r) => r.method === 'PATCH').map((r) => r.body)).toEqual([
      { name: 'Wattana Hospital' },
    ]);
  });

  it('AC-02/a new unit is not a boundary until marked', async () => {
    serve(fakeTree().replies());
    renderAt(<UnitsScreen />, '/admin/units');
    await screen.findByRole('button', { name: 'Edit Ward 5' });
    const add = formTitled('Add a unit');
    await userEvent.type(within(add).getByLabelText('Name'), 'ICU');
    await userEvent.click(within(add).getByRole('button', { name: 'Add unit' }));
    await screen.findByRole('button', { name: 'Edit ICU' });
    expect(treeRows()).toContain('— ICUEdit ICU');
  });
});

// fakeTracks is the API's tracks with its rules: a unique track name, at
// least one rank, rank names unique within the track.
function fakeTracks(initial: Track[] = [nursing]) {
  const tracks = initial.map((t) => ({ ...t }));
  let next = 200;
  return {
    'GET /api/v1/tracks': () => json(tracks),
    'POST /api/v1/tracks': async (r: Request) => {
      const body = (await r.json()) as { name: string; ranks: string[] };
      if (!body.name.trim()) return apiError(422, 'name_required');
      if (body.ranks.length === 0) return apiError(422, 'no_ranks');
      if (new Set(body.ranks).size !== body.ranks.length) {
        return apiError(422, 'rank_name_repeated');
      }
      if (tracks.some((t) => t.name === body.name)) return apiError(409, 'track_name_taken');
      const t: Track = {
        id: uuid(next++),
        name: body.name,
        ranks: body.ranks.map((name, i) => ({ id: uuid(next++), name, level: i + 1 })),
      };
      tracks.push(t);
      return json(t, 201);
    },
  } satisfies Record<string, Reply>;
}

function ranksOf(track: string): string[] {
  const section = screen.getByRole('heading', { name: track }).closest('section');
  if (!section) throw new Error(`no track ${track}`);
  return within(section)
    .getAllByRole('listitem')
    .map((li) => li.textContent);
}

const RANKS = 'Ranks, one per line, from the lowest to the highest';

describe('AC-03 tracks and ranks through the screen (QA)', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-03/defines a track with ordered ranks; it is listed beside the others, each with its own ranks in order', async () => {
    const seen = serve(fakeTracks());
    renderAt(<TracksScreen />, '/admin/tracks');
    await screen.findByRole('heading', { name: 'Nursing' });
    await userEvent.type(screen.getByLabelText('Track name'), 'Pharmacy');
    await userEvent.type(screen.getByLabelText(RANKS), 'Assistant{enter}Pharmacist{enter}Chief');
    await userEvent.click(screen.getByRole('button', { name: 'Add track' }));
    await screen.findByRole('heading', { name: 'Pharmacy' });
    expect(ranksOf('Pharmacy')).toEqual(['Assistant', 'Pharmacist', 'Chief']);
    expect(ranksOf('Nursing')).toEqual(['PN', 'RN']);
    expect(screen.getByLabelText('Track name')).toHaveValue('');
    expect(screen.getByLabelText(RANKS)).toHaveValue('');
    expect(seen.filter((r) => r.method === 'POST').map((r) => r.body)).toEqual([
      { name: 'Pharmacy', ranks: ['Assistant', 'Pharmacist', 'Chief'] },
    ]);
  });

  it('AC-03/a track with a single rank is accepted', async () => {
    serve(fakeTracks([]));
    renderAt(<TracksScreen />, '/admin/tracks');
    await userEvent.type(await screen.findByLabelText('Track name'), 'Porters');
    await userEvent.type(screen.getByLabelText(RANKS), 'Porter');
    await userEvent.click(screen.getByRole('button', { name: 'Add track' }));
    await screen.findByRole('heading', { name: 'Porters' });
    expect(ranksOf('Porters')).toEqual(['Porter']);
  });

  it('AC-03/says why a track is refused, keeping what was typed', async () => {
    serve(fakeTracks());
    renderAt(<TracksScreen />, '/admin/tracks');
    await userEvent.type(await screen.findByLabelText('Track name'), 'Nursing');
    await userEvent.type(screen.getByLabelText(RANKS), 'A{enter}B');
    await userEvent.click(screen.getByRole('button', { name: 'Add track' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Another track has this name.');
    expect(screen.getByLabelText('Track name')).toHaveValue('Nursing');
    expect(screen.getByLabelText(RANKS)).toHaveValue('A\nB');

    await userEvent.clear(screen.getByLabelText('Track name'));
    await userEvent.type(screen.getByLabelText('Track name'), 'Lab');
    await userEvent.clear(screen.getByLabelText(RANKS));
    await userEvent.type(screen.getByLabelText(RANKS), '   {enter}  ');
    await userEvent.click(screen.getByRole('button', { name: 'Add track' }));
    await waitFor(() => {
      expect(screen.getByRole('alert')).toHaveTextContent('A track needs at least one rank.');
    });
    expect(screen.queryByRole('heading', { name: 'Lab' })).not.toBeInTheDocument();
  });

  it('AC-03/while a track is being added, the button cannot be pressed again', async () => {
    const adding = deferred();
    const seen = serve({ ...fakeTracks(), 'POST /api/v1/tracks': adding.reply });
    renderAt(<TracksScreen />, '/admin/tracks');
    await userEvent.type(await screen.findByLabelText('Track name'), 'Lab');
    await userEvent.type(screen.getByLabelText(RANKS), 'Tech');
    await userEvent.click(screen.getByRole('button', { name: 'Add track' }));
    await waitFor(() => {
      expect(screen.getByRole('button', { name: 'Add track' })).toBeDisabled();
    });
    await userEvent.click(screen.getByRole('button', { name: 'Add track' }));
    adding.answer(apiError(500, 'internal'));
    await waitFor(() => {
      expect(screen.getByRole('button', { name: 'Add track' })).toBeEnabled();
    });
    expect(screen.getByRole('alert')).toBeInTheDocument();
    expect(seen.filter((r) => r.method === 'POST')).toHaveLength(1);
  });

  it('AC-03/in Thai: the list, the form and a refusal', async () => {
    setLanguage('th');
    serve(fakeTracks());
    renderAt(<TracksScreen />, '/admin/tracks');
    expect(await screen.findByRole('heading', { name: 'สายงานและระดับ' })).toBeInTheDocument();
    await screen.findByRole('heading', { name: 'Nursing' });
    await userEvent.type(screen.getByLabelText('ชื่อสายงาน'), 'เภสัช');
    await userEvent.type(
      screen.getByLabelText('ระดับ บรรทัดละหนึ่งระดับ จากต่ำสุดไปสูงสุด'),
      'ผู้ช่วย{enter}ผู้ช่วย',
    );
    await userEvent.click(screen.getByRole('button', { name: 'เพิ่มสายงาน' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'แต่ละระดับในสายงานต้องมีชื่อไม่ซ้ำกัน',
    );
  });
});

const night: ShiftType = {
  ...morning,
  id: uuid(21),
  code: 'ด',
  label: 'Night',
  start: '20:00',
  lengthMinutes: 720,
  unitId: ward.id,
};
const pharmacy: Track = {
  id: uuid(30),
  name: 'Pharmacy',
  ranks: [{ id: uuid(31), name: 'Pharmacist', level: 1 }],
};

// fakeShiftTypes is the API's shift types with its rules: a code is one
// word of at most 16 characters, unique for its track and unit; a start is
// a time of day; a length is 1 to 1440 minutes. A change replaces every
// field.
function fakeShiftTypes(initial: ShiftType[] = [morning, night]) {
  let types = initial.map((t) => ({ ...t }));
  let next = 300;
  const check = (t: ShiftType): Response | null => {
    if (!/^\S{1,16}$/u.test(t.code)) return apiError(422, 'shift_code_invalid', { max: 16 });
    if (!/^([01]\d|2[0-3]):[0-5]\d$/.test(t.start)) return apiError(422, 'shift_start_invalid');
    if (!(t.lengthMinutes >= 1 && t.lengthMinutes <= 1440)) {
      return apiError(422, 'shift_length_invalid');
    }
    if (
      types.some(
        (o) =>
          o.id !== t.id && o.code === t.code && o.trackId === t.trackId && o.unitId === t.unitId,
      )
    ) {
      return apiError(409, 'shift_code_taken');
    }
    return null;
  };
  const replies: Record<string, Reply> = {
    'GET /api/v1/shift-types': () => json(types),
    'GET /api/v1/tracks': () => json([nursing, pharmacy]),
    'GET /api/v1/units': () => json(fixtureUnits),
    'POST /api/v1/shift-types': async (r) => {
      const t = { ...((await r.json()) as ShiftType), id: uuid(next++) };
      const refused = check(t);
      if (refused) return refused;
      types.push(t);
      return json(t, 201);
    },
  };
  for (const id of [morning.id ?? '', night.id ?? '']) {
    replies[`PUT /api/v1/shift-types/${id}`] = async (r) => {
      const t = { ...((await r.json()) as ShiftType), id };
      const refused = check(t);
      if (refused) return refused;
      types = types.map((o) => (o.id === id ? t : o));
      return json(t);
    };
  }
  return replies;
}

function typeRows(): string[] {
  return screen
    .getAllByRole('row')
    .slice(1)
    .map((r) => r.textContent);
}

async function fill(label: string, value: string) {
  const field = screen.getByLabelText(label);
  await userEvent.clear(field);
  if (value) await userEvent.type(field, value);
}

describe('AC-04 shift types through the screen (QA)', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  it('AC-04/defines a type for another track and the whole organisation; it is listed with its hours, crossing midnight', async () => {
    const seen = serve(fakeShiftTypes());
    renderAt(<ShiftTypesScreen />, '/admin/shift-types');
    await screen.findByText('Ward 5', { selector: 'td' });
    expect(screen.getByRole('heading', { name: 'Add a shift type' })).toBeInTheDocument();
    await userEvent.type(screen.getByLabelText('Code'), 'ดึก');
    await userEvent.type(screen.getByLabelText('Label'), 'Late');
    await fill('Start time', '23:30');
    await fill('Length in minutes', '61');
    await userEvent.selectOptions(screen.getByLabelText('Track'), pharmacy.id);
    expect(screen.getByLabelText('Unit')).toHaveValue('');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await screen.findByRole('button', { name: 'Edit ดึก' });
    expect(typeRows()[2]).toBe('ดึกLate23:30–00:31 (next day)PharmacyWhole organisationEdit ดึก');
    const body = seen.find((r) => r.method === 'POST')?.body;
    expect(body).toEqual({
      code: 'ดึก',
      label: 'Late',
      start: '23:30',
      lengthMinutes: 61,
      colour: '#3b82f6',
      trackId: pharmacy.id,
    });
    expect(body).not.toHaveProperty('unitId');
    expect(screen.getByLabelText('Code')).toHaveValue('');
  });

  it('AC-04/shows a type ending exactly at midnight without the next-day mark, and one a minute past with it', async () => {
    serve(
      fakeShiftTypes([
        {
          ...morning,
          id: uuid(40),
          code: 'บ',
          label: 'Evening',
          start: '16:00',
          lengthMinutes: 480,
        },
        { ...morning, id: uuid(41), code: 'บด', label: 'Late', start: '16:00', lengthMinutes: 481 },
        { ...morning, id: uuid(42), code: 'ย', label: 'Day', start: '00:00', lengthMinutes: 1 },
      ]),
    );
    renderAt(<ShiftTypesScreen />, '/admin/shift-types');
    await screen.findByRole('button', { name: 'Edit บ' });
    await waitFor(() => {
      expect(typeRows()).toEqual([
        'บEvening16:00–00:00NursingWhole organisationEdit บ',
        'บดLate16:00–00:01 (next day)NursingWhole organisationEdit บด',
        'ยDay00:00–00:01NursingWhole organisationEdit ย',
      ]);
    });
  });

  it('AC-04/changes a type picked: every field is sent to its own address and the list shows the change', async () => {
    const seen = serve(fakeShiftTypes());
    renderAt(<ShiftTypesScreen />, '/admin/shift-types');
    await userEvent.click(await screen.findByRole('button', { name: 'Edit ช' }));
    expect(screen.getByRole('heading', { name: 'Edit ช' })).toBeInTheDocument();
    expect(screen.getByLabelText('Code')).toHaveValue('ช');
    expect(screen.getByLabelText('Start time')).toHaveValue('08:00');
    await fill('Label', 'Morning long');
    await fill('Length in minutes', '600');
    await userEvent.selectOptions(screen.getByLabelText('Unit'), ward.id);
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(typeRows()[0]).toBe('ชMorning long08:00–18:00NursingWard 5Edit ช');
    });
    expect(screen.getByRole('heading', { name: 'Add a shift type' })).toBeInTheDocument();
    expect(seen.filter((r) => r.method === 'PUT' || r.method === 'POST')).toEqual([
      {
        method: 'PUT',
        path: `/api/v1/shift-types/${morning.id ?? ''}`,
        body: {
          code: 'ช',
          label: 'Morning long',
          start: '08:00',
          lengthMinutes: 600,
          colour: '#ffd700',
          trackId: nursing.id,
          unitId: ward.id,
        },
      },
    ]);
  });

  it('AC-04/cancelling a change sends nothing and returns to adding a type', async () => {
    const seen = serve(fakeShiftTypes());
    renderAt(<ShiftTypesScreen />, '/admin/shift-types');
    await userEvent.click(await screen.findByRole('button', { name: 'Edit ด' }));
    await fill('Label', 'Changed');
    await userEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(screen.getByRole('heading', { name: 'Add a shift type' })).toBeInTheDocument();
    expect(screen.getByLabelText('Label')).toHaveValue('');
    expect(screen.queryByRole('button', { name: 'Cancel' })).not.toBeInTheDocument();
    expect(seen.filter((r) => r.method !== 'GET')).toEqual([]);
  });

  it('AC-04/says why a type is refused, keeping what was typed', async () => {
    serve(fakeShiftTypes());
    renderAt(<ShiftTypesScreen />, '/admin/shift-types');
    await screen.findByRole('button', { name: 'Edit ช' });
    await userEvent.type(screen.getByLabelText('Code'), 'ABCDEFGHIJKLMNOPQ');
    await userEvent.type(screen.getByLabelText('Label'), 'Too long');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'A code is one word of at most 16 characters.',
    );
    expect(screen.getByLabelText('Code')).toHaveValue('ABCDEFGHIJKLMNOPQ');

    await fill('Code', 'ช');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(screen.getByRole('alert')).toHaveTextContent(
        'This track already has a shift type with this code here.',
      );
    });
    // The same code is free for another track.
    await userEvent.selectOptions(screen.getByLabelText('Track'), pharmacy.id);
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(screen.getAllByRole('button', { name: 'Edit ช' })).toHaveLength(2);
    });
  });

  it('AC-04/while a type is being saved, the button cannot be pressed again', async () => {
    const saving = deferred();
    const seen = serve({ ...fakeShiftTypes(), 'POST /api/v1/shift-types': saving.reply });
    renderAt(<ShiftTypesScreen />, '/admin/shift-types');
    await screen.findByRole('button', { name: 'Edit ช' });
    await userEvent.type(screen.getByLabelText('Code'), 'บ');
    await userEvent.type(screen.getByLabelText('Label'), 'Evening');
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => {
      expect(screen.getByRole('button', { name: 'Save' })).toBeDisabled();
    });
    await userEvent.click(screen.getByRole('button', { name: 'Save' }));
    saving.answer(apiError(422, 'shift_length_invalid'));
    expect(await screen.findByRole('alert')).toHaveTextContent('A shift lasts 1 to 1440 minutes.');
    expect(screen.getByRole('button', { name: 'Save' })).toBeEnabled();
    expect(seen.filter((r) => r.method === 'POST')).toHaveLength(1);
  });

  it('AC-04/in Thai: the list with the next-day mark and the whole organisation, the form and a refusal', async () => {
    setLanguage('th');
    serve(fakeShiftTypes());
    renderAt(<ShiftTypesScreen />, '/admin/shift-types');
    expect(await screen.findByRole('heading', { name: 'ประเภทเวร' })).toBeInTheDocument();
    await screen.findByText('Ward 5', { selector: 'td' });
    expect(typeRows()).toEqual([
      'ชMorning08:00–16:00Nursingทั้งองค์กรแก้ไข ช',
      'ดNight20:00–08:00 (วันถัดไป)NursingWard 5แก้ไข ด',
    ]);
    expect(screen.getByRole('heading', { name: 'เพิ่มประเภทเวร' })).toBeInTheDocument();
    for (const label of [
      'รหัส',
      'ชื่อเวร',
      'เวลาเริ่ม',
      'ความยาว (นาที)',
      'สี',
      'สายงาน',
      'หน่วยงาน',
    ]) {
      expect(screen.getByLabelText(label)).toBeInTheDocument();
    }
    await userEvent.type(screen.getByLabelText('รหัส'), 'ช');
    await userEvent.type(screen.getByLabelText('ชื่อเวร'), 'เช้า');
    await userEvent.click(screen.getByRole('button', { name: 'บันทึก' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'สายงานนี้มีประเภทเวรรหัสนี้ที่หน่วยนี้อยู่แล้ว',
    );
  });
});
