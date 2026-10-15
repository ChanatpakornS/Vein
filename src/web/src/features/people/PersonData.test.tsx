import { fireEvent, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { vi } from 'vitest';
import type { PersonalData } from '@/lib/api/types';
import type { PersonDetail } from '@/lib/api/types';
import { browser } from '@/lib/browser';
import { setLanguage } from '@/lib/i18n';
import { nursing, units, ward } from '@/test/admin';
import { apiError, json } from '@/test/fetch';
import { renderAt } from '@/test/render';
import { serve } from '@/test/session';
import { PeopleScreen } from './PeopleScreen';

const ann: PersonDetail = {
  id: '00000000-0000-4000-8000-000000000031',
  staffId: 'N0001',
  name: 'Ann',
  trackId: nursing.id,
  rankId: nursing.ranks[1]?.id ?? '',
  homeUnitId: ward.id,
  secondaryUnitIds: [],
  active: false,
  erased: false,
};

const annData: PersonalData = {
  exportedAt: '2026-11-11T17:30:00Z',
  person: {
    id: ann.id,
    staffId: 'N0001',
    name: 'Ann',
    track: 'Nursing',
    rank: 'RN',
    active: false,
    createdAt: '2026-10-01T03:00:00Z',
    deactivatedAt: '2026-11-01T03:00:00Z',
    hasPassword: true,
  },
  units: [{ name: 'Ward 5', home: true }],
  roles: [],
  shifts: [],
  listings: [],
  requests: [],
  decisions: [],
  notices: [],
  actions: [],
};

const sure = 'I understand erasing cannot be undone. The audit log keeps their name.';

// people serves the people list, as current() is at each read.
function people(current: () => PersonDetail, extra: Parameters<typeof serve>[0] = {}) {
  return serve({
    'GET /api/v1/people': () => json([current()]),
    'GET /api/v1/tracks': () => json([nursing]),
    'GET /api/v1/units': () => json(units),
    ...extra,
  });
}

describe('AC-61 a person’s data, for whoever manages people', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('AC-61 downloads a person’s data to hand them, named for the Bangkok day', async () => {
    const saveText = vi.spyOn(browser, 'saveText').mockImplementation(() => undefined);
    people(() => ann, { [`GET /api/v1/people/${ann.id}/data`]: () => json(annData) });
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.click(await screen.findByRole('button', { name: 'Units and invite for Ann' }));
    await userEvent.click(screen.getByRole('button', { name: 'Download this person’s data' }));
    await waitFor(() => {
      expect(saveText).toHaveBeenCalledWith(
        'vein-data-N0001-2026-11-12.json',
        expect.any(String),
        'application/json',
      );
    });
    const text = saveText.mock.calls[0]?.[1] ?? '';
    expect(JSON.parse(text)).toEqual(annData);
  });

  it('AC-61 says why a person’s data cannot be had', async () => {
    const saveText = vi.spyOn(browser, 'saveText').mockImplementation(() => undefined);
    people(() => ann, {
      [`GET /api/v1/people/${ann.id}/data`]: () => apiError(403, 'forbidden'),
    });
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.click(await screen.findByRole('button', { name: 'Units and invite for Ann' }));
    await userEvent.click(screen.getByRole('button', { name: 'Download this person’s data' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('You are not allowed to do this.');
    expect(saveText).not.toHaveBeenCalled();
  });

  it('AC-61 erases an inactive person’s data once the admin is sure', async () => {
    let current = ann;
    const seen = people(() => current, {
      [`POST /api/v1/people/${ann.id}/erase`]: () => {
        current = { ...ann, name: '(erased)', staffId: 'erased-0000', erased: true };
        return json(current);
      },
    });
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.click(await screen.findByRole('button', { name: 'Units and invite for Ann' }));
    const erase = screen.getByRole('button', { name: 'Erase their data' });
    expect(erase).toBeDisabled();
    await userEvent.click(screen.getByLabelText(sure));
    await userEvent.click(erase);
    expect(await screen.findByText('This person’s data was erased.')).toBeInTheDocument();
    expect(screen.getByRole('cell', { name: '(erased)' })).toBeInTheDocument();
    expect(screen.getByRole('cell', { name: 'Erased' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Reactivate/ })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Erase their data' })).not.toBeInTheDocument();
    expect(screen.queryByText(/one-time code/)).not.toBeInTheDocument();
    expect(seen).toContainEqual({
      method: 'POST',
      path: `/api/v1/people/${ann.id}/erase`,
      body: undefined,
    });
  });

  it('AC-61 shows an erased person as erased, in Thai too', async () => {
    setLanguage('th');
    people(() => ({ ...ann, name: '(erased)', staffId: 'erased-0000', erased: true }));
    renderAt(<PeopleScreen />, '/admin/people');
    expect(await screen.findByRole('cell', { name: '(ลบข้อมูลแล้ว)' })).toBeInTheDocument();
    expect(screen.getByRole('cell', { name: 'ลบข้อมูลแล้ว' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /เปิดการใช้งาน/ })).not.toBeInTheDocument();
  });

  it('AC-61 an active person is deactivated first', async () => {
    people(() => ({ ...ann, active: true }));
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.click(await screen.findByRole('button', { name: 'Units and invite for Ann' }));
    expect(
      screen.getByText('A person’s data can be erased once they are deactivated.'),
    ).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Erase their data' })).not.toBeInTheDocument();
  });

  it('AC-61 says why an erasure is refused', async () => {
    people(() => ann, {
      [`POST /api/v1/people/${ann.id}/erase`]: () => apiError(409, 'person_active'),
    });
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.click(await screen.findByRole('button', { name: 'Units and invite for Ann' }));
    await userEvent.click(screen.getByLabelText(sure));
    await userEvent.click(screen.getByRole('button', { name: 'Erase their data' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Only an inactive person’s data can be erased. Deactivate them first.',
    );
  });
});

describe('AC-61 the erasure confirmation and the panel’s actions', () => {
  beforeEach(() => {
    setLanguage('en');
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  async function openAnn() {
    renderAt(<PeopleScreen />, '/admin/people');
    await userEvent.click(await screen.findByRole('button', { name: 'Units and invite for Ann' }));
  }

  it('AC-61 a failed erasure asks for the confirmation again', async () => {
    people(() => ann, {
      [`POST /api/v1/people/${ann.id}/erase`]: () => apiError(409, 'person_active'),
    });
    await openAnn();
    await userEvent.click(screen.getByLabelText(sure));
    await userEvent.click(screen.getByRole('button', { name: 'Erase their data' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Only an inactive person’s data can be erased. Deactivate them first.',
    );
    await waitFor(() => {
      expect(screen.getByLabelText(sure)).not.toBeChecked();
    });
    expect(screen.getByRole('button', { name: 'Erase their data' })).toBeDisabled();
  });

  it('AC-61 switching a person on and off again asks for the confirmation again', async () => {
    let current = ann;
    people(() => current, {
      [`PUT /api/v1/people/${ann.id}/active`]: async (request) => {
        const { active } = (await request.json()) as { active: boolean };
        current = { ...current, active };
        return json(current);
      },
    });
    await openAnn();
    await userEvent.click(screen.getByLabelText(sure));
    await userEvent.click(screen.getByRole('button', { name: 'Switch on Ann' }));
    expect(
      await screen.findByText('A person’s data can be erased once they are deactivated.'),
    ).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: 'Switch off Ann' }));
    const box = await screen.findByLabelText(sure);
    expect(box).not.toBeChecked();
    expect(screen.getByRole('button', { name: 'Erase their data' })).toBeDisabled();
  });

  it('AC-61 erasing neither frees Download mid-request nor shows its late failure', async () => {
    let fail: (r: Response) => void = () => undefined;
    people(() => ann, {
      [`GET /api/v1/people/${ann.id}/data`]: () =>
        new Promise<Response>((resolve) => {
          fail = resolve;
        }),
      [`POST /api/v1/people/${ann.id}/erase`]: () => apiError(409, 'person_active'),
    });
    await openAnn();
    const download = screen.getByRole('button', { name: 'Download this person’s data' });
    await userEvent.click(download);
    await waitFor(() => {
      expect(download).toBeDisabled();
    });
    await userEvent.click(screen.getByLabelText(sure));
    await userEvent.click(screen.getByRole('button', { name: 'Erase their data' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Only an inactive person’s data can be erased.',
    );
    expect(download).toBeDisabled();
    fail(apiError(403, 'forbidden'));
    await waitFor(() => {
      expect(download).toBeEnabled();
    });
    expect(screen.queryByText('You are not allowed to do this.')).not.toBeInTheDocument();
  });

  it('AC-61 a double click downloads and erases once', async () => {
    const saveText = vi.spyOn(browser, 'saveText').mockImplementation(() => undefined);
    const seen = people(() => ann, {
      [`GET /api/v1/people/${ann.id}/data`]: () => json(annData),
      [`POST /api/v1/people/${ann.id}/erase`]: () => apiError(409, 'person_active'),
    });
    await openAnn();
    const download = screen.getByRole('button', { name: 'Download this person’s data' });
    fireEvent.click(download);
    fireEvent.click(download);
    await waitFor(() => {
      expect(saveText).toHaveBeenCalled();
    });
    await userEvent.click(screen.getByLabelText(sure));
    const erase = screen.getByRole('button', { name: 'Erase their data' });
    fireEvent.click(erase);
    fireEvent.click(erase);
    expect(await screen.findByRole('alert')).toBeInTheDocument();
    expect(seen.filter((r) => r.path === `/api/v1/people/${ann.id}/data`)).toHaveLength(1);
    expect(seen.filter((r) => r.method === 'POST')).toHaveLength(1);
    expect(saveText).toHaveBeenCalledTimes(1);
  });

  it('AC-61 says when the data file could not be saved', async () => {
    vi.spyOn(browser, 'saveText').mockImplementation(() => {
      throw new Error('no download');
    });
    people(() => ann, { [`GET /api/v1/people/${ann.id}/data`]: () => json(annData) });
    await openAnn();
    await userEvent.click(screen.getByRole('button', { name: 'Download this person’s data' }));
    expect(await screen.findByRole('alert')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Download this person’s data' })).toBeEnabled();
  });

  it('AC-61 after erasing, focus moves to the panel’s erased status', async () => {
    let current = ann;
    people(() => current, {
      [`POST /api/v1/people/${ann.id}/erase`]: () => {
        current = { ...ann, name: '(erased)', staffId: 'erased-0000', erased: true };
        return json(current);
      },
    });
    await openAnn();
    await userEvent.click(screen.getByLabelText(sure));
    await userEvent.click(screen.getByRole('button', { name: 'Erase their data' }));
    const status = await screen.findByText('This person’s data was erased.');
    await waitFor(() => {
      expect(status).toHaveFocus();
    });
  });
});
