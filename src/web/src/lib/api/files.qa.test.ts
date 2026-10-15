import { vi } from 'vitest';
import { browser } from '@/lib/browser';
import { savePersonalData } from './files';
import type { PersonalData } from './types';

// data was exported just after midnight in Bangkok on 12 November, while it
// was still 11 November in UTC.
const data: PersonalData = {
  exportedAt: '2026-11-11T17:30:00Z',
  person: {
    id: '6f1c2a52-6a0e-4c47-9d1a-0b5f7f2b1e01',
    staffId: 'A0001',
    name: 'สมชาย ใจดี',
    track: 'Nursing',
    rank: 'RN',
    active: true,
    createdAt: '2026-10-01T03:00:00Z',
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

describe('saving a person’s data (QA)', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('offers it once as JSON indented by two spaces, named for the staff ID and the Bangkok day', () => {
    const saveText = vi.spyOn(browser, 'saveText').mockImplementation(() => undefined);
    savePersonalData(data);
    expect(saveText).toHaveBeenCalledTimes(1);
    expect(saveText).toHaveBeenCalledWith(
      'vein-data-A0001-2026-11-12.json',
      JSON.stringify(data, null, 2),
      'application/json',
    );
    const text = saveText.mock.calls[0]?.[1] ?? '';
    expect(text.split('\n').slice(0, 3)).toEqual([
      '{',
      '  "exportedAt": "2026-11-11T17:30:00Z",',
      '  "person": {',
    ]);
  });
});
