import type { Session } from '@/lib/api/client';
import { json, mockFetch, type Reply } from './fetch';

// session is a signed-in person with a password and no LINE link, at a
// hospital where LINE cannot be linked yet, changed by overrides.
export function session(overrides: Partial<Session> = {}): Session {
  return {
    person: { id: '6f1c2a52-6a0e-4c47-9d1a-0b5f7f2b1e01', staffId: 'A0001', name: 'สมชาย ใจดี' },
    passwordSet: true,
    lineLinked: false,
    lineAvailable: false,
    grants: [],
    units: [],
    ...overrides,
  };
}

// serve mocks the API: the organisation every page's frame asks for, no
// notices, no shifts and no trades for the home screen, and the given
// replies.
export function serve(replies: Record<string, Reply>) {
  return mockFetch({
    'GET /api/v1/org': () =>
      json({
        name: 'โรงพยาบาลวัฒนา',
        slug: 'wattana',
        defaultLanguage: 'th',
        timeZone: 'Asia/Bangkok',
      }),
    'GET /api/v1/notifications': () => json({ unread: 0, notices: [] }),
    'GET /api/v1/my-shifts': () => json({ timeZone: 'Asia/Bangkok', shifts: [] }),
    'GET /api/v1/open-shifts': () => json({ timeZone: 'Asia/Bangkok', shifts: [] }),
    'GET /api/v1/my-trades': () => json({ timeZone: 'Asia/Bangkok', listings: [], requests: [] }),
    'GET /api/v1/units': () => json([]),
    'GET /api/v1/shift-types': () => json([]),
    ...replies,
  });
}
