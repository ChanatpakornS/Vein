import { QueryClientProvider } from '@tanstack/react-query';
import { cleanup, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { ReactElement } from 'react';
import type { Session } from '@/lib/api/client';
import { keys, newQueryClient } from '@/lib/api/queries';
import { SessionGate } from '@/components/ui/SessionGate';
import { applyDefaultLanguage, i18n, setLanguage } from '@/lib/i18n';
import { apiError, json, mockFetch } from '@/test/fetch';
import { location } from '@/test/navigation';
import { renderAt } from '@/test/render';
import { serve, session } from '@/test/session';
import { AdminHomeScreen } from '@/features/setup/AdminHomeScreen';
import { HomeScreen } from '@/features/home/HomeScreen';
import { SignInScreen, safeNext } from '@/features/auth/SignInScreen';

// QA acceptance tests for AC-07 and AC-08 as VEIN-036 scopes them: admin
// home shows the setup checklist and marks or reopens steps; the app starts
// in the organisation's default language; ?next= survives sign-in and only
// ever names a page of this app; signing in as someone else forgets their
// data. They drive the real screens, SessionGate and query cache against a
// fake API.

const STEPS = ['tree', 'tracks', 'shift_types', 'people', 'roles', 'rules', 'settings'] as const;
const LABELS = [
  'Unit tree',
  'Tracks and ranks',
  'Shift types',
  'People',
  'Roles',
  'Rules',
  'Settings',
];
const PAGES = [
  '/admin/units',
  '/admin/tracks',
  '/admin/shift-types',
  '/admin/people',
  '/admin/roles',
  '/admin/rules',
  '/admin/settings',
];
const label = (i: number): string => LABELS[i] ?? '';
const UNIT = '0b5f7f2b-1e01-4c47-9d1a-6f1c2a526a0e';
const admin = (): Session => session({ grants: [{ unitId: UNIT, permissions: ['org.manage'] }] });

function checklist(done: readonly string[]) {
  return {
    steps: STEPS.map((step) =>
      done.includes(step)
        ? { step, done: true, doneAt: '2026-10-08T02:00:00Z' }
        : { step, done: false },
    ),
  };
}

// fakeSetup is the API's checklist for one organisation, with the server's
// rule that only a person with org.manage may read or change it.
function fakeSetup(canManage: () => boolean, initial: readonly string[] = []) {
  let done = [...initial];
  const replies: Record<string, (r: Request) => Response | Promise<Response>> = {
    'GET /api/v1/setup': () => (canManage() ? json(checklist(done)) : apiError(403, 'forbidden')),
  };
  for (const step of STEPS) {
    replies[`PUT /api/v1/setup/steps/${step}`] = async (r) => {
      if (!canManage()) {
        return apiError(403, 'forbidden');
      }
      const body = (await r.json()) as { done: boolean };
      done = body.done ? [...new Set([...done, step])] : done.filter((s) => s !== step);
      return json(checklist(done));
    };
  }
  return replies;
}

function adminPage(): ReactElement {
  return (
    <SessionGate>
      <AdminHomeScreen />
    </SessionGate>
  );
}

async function arriveAt(path: string) {
  await waitFor(() => {
    expect(location()).toBe(path);
  });
}

async function signIn(staffId: string) {
  await userEvent.type(await screen.findByLabelText('Staff ID'), staffId);
  await userEvent.type(screen.getByLabelText('Password'), 'correct horse 1');
  await userEvent.click(screen.getByRole('button', { name: 'Sign in' }));
}

function rows() {
  return screen.getAllByRole('listitem');
}

describe('AC-07 admin home: who sees it and who is refused (QA)', () => {
  it('AC-07/a visitor without a session at /admin signs in and lands back on /admin', async () => {
    setLanguage('en');
    let signedIn = false;
    serve({
      'GET /api/v1/session': () => (signedIn ? json(admin()) : apiError(401, 'no_session')),
      'POST /api/v1/session': () => {
        signedIn = true;
        return json(admin());
      },
      ...fakeSetup(() => signedIn),
    });
    renderAt(adminPage(), '/admin');
    await arriveAt('/sign-in?next=%2Fadmin');
    expect(screen.queryByRole('list')).not.toBeInTheDocument();

    cleanup();
    renderAt(<SignInScreen />, '/sign-in?next=%2Fadmin');
    await signIn('A0001');
    await arriveAt('/admin');

    cleanup();
    renderAt(adminPage(), '/admin');
    expect(
      await screen.findByRole('heading', { name: 'Set up your hospital' }),
    ).toBeInTheDocument();
    expect(await screen.findAllByRole('listitem')).toHaveLength(7);
  });

  it('AC-07/a signed-in person without org.manage is refused: the refusal, no checklist, no buttons', async () => {
    setLanguage('en');
    const seen = serve({
      'GET /api/v1/session': () => json(session()),
      ...fakeSetup(() => false),
    });
    renderAt(adminPage(), '/admin');
    expect(await screen.findByRole('alert')).toHaveTextContent('You are not allowed to do this.');
    expect(screen.queryAllByRole('listitem')).toHaveLength(0);
    expect(screen.queryByRole('button', { name: /^Mark|^Reopen/ })).not.toBeInTheDocument();
    expect(screen.queryByText(/steps done/)).not.toBeInTheDocument();
    expect(screen.queryByText('Loading…')).not.toBeInTheDocument();
    expect(seen.filter((r) => r.method === 'PUT')).toEqual([]);
  });

  it('AC-07/home links to admin home for org.manage at any unit, among other permissions', async () => {
    setLanguage('en');
    serve({
      'GET /api/v1/session': () =>
        json(
          session({
            grants: [
              { unitId: UNIT, permissions: ['trade.approve'] },
              {
                unitId: '7a1c2a52-6a0e-4c47-9d1a-0b5f7f2b1e01',
                permissions: ['roster.manage', 'org.manage'],
              },
            ],
          }),
        ),
    });
    renderAt(<HomeScreen />, '/');
    expect(await screen.findByRole('link', { name: 'Set up the hospital' })).toHaveAttribute(
      'href',
      '/admin',
    );
  });

  it('AC-07/home has no admin link for a person whose grants lack org.manage', async () => {
    setLanguage('en');
    serve({
      'GET /api/v1/session': () =>
        json(
          session({
            grants: [
              { unitId: UNIT, permissions: ['people.manage', 'roles.manage', 'roster.manage'] },
            ],
          }),
        ),
    });
    renderAt(<HomeScreen />, '/');
    expect(await screen.findByRole('heading', { name: /สมชาย ใจดี/ })).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Set up the hospital' })).not.toBeInTheDocument();
  });
});

describe('AC-07 the setup checklist (QA)', () => {
  it('AC-07/a new organisation: seven steps in order, none done, each linked and markable', async () => {
    setLanguage('en');
    serve({ 'GET /api/v1/session': () => json(admin()), ...fakeSetup(() => true) });
    renderAt(adminPage(), '/admin');
    expect(await screen.findByText('0 of 7 steps done')).toBeInTheDocument();
    const items = rows();
    expect(items).toHaveLength(7);
    items.forEach((li, i) => {
      const link = within(li).getByRole('link');
      expect(link).toHaveTextContent(`${String(i + 1)}. ${label(i)}`);
      expect(link).toHaveAttribute('href', PAGES[i]);
      expect(li).toHaveTextContent('Not done');
      expect(within(li).getByRole('button')).toHaveAccessibleName(`Mark ${label(i)} done`);
    });
  });

  it('AC-07/every step can be reopened once all are done', async () => {
    setLanguage('en');
    serve({ 'GET /api/v1/session': () => json(admin()), ...fakeSetup(() => true, STEPS) });
    renderAt(adminPage(), '/admin');
    expect(await screen.findByText('7 of 7 steps done')).toBeInTheDocument();
    rows().forEach((li, i) => {
      expect(li).toHaveTextContent('Done');
      expect(li).not.toHaveTextContent('Not done');
      expect(within(li).getByRole('button')).toHaveAccessibleName(`Reopen ${label(i)}`);
    });
  });

  it('AC-07/marks the last step done and reopens the first, as the API answers', async () => {
    setLanguage('en');
    const seen = serve({
      'GET /api/v1/session': () => json(admin()),
      ...fakeSetup(() => true, ['tree']),
    });
    renderAt(adminPage(), '/admin');
    await userEvent.click(await screen.findByRole('button', { name: 'Mark Settings done' }));
    expect(await screen.findByText('2 of 7 steps done')).toBeInTheDocument();
    expect(rows()[6]).toHaveTextContent('Done');
    await userEvent.click(screen.getByRole('button', { name: 'Reopen Unit tree' }));
    expect(await screen.findByText('1 of 7 steps done')).toBeInTheDocument();
    expect(rows()[0]).toHaveTextContent('Not done');
    expect(screen.getByRole('button', { name: 'Mark Unit tree done' })).toBeEnabled();
    expect(seen.filter((r) => r.method === 'PUT')).toEqual([
      { method: 'PUT', path: '/api/v1/setup/steps/settings', body: { done: true } },
      { method: 'PUT', path: '/api/v1/setup/steps/tree', body: { done: false } },
    ]);
  });

  it('AC-07/every button waits while a step is being marked', async () => {
    setLanguage('en');
    let answer: (r: Response) => void = () => undefined;
    serve({
      'GET /api/v1/session': () => json(admin()),
      'GET /api/v1/setup': () => json(checklist([])),
      'PUT /api/v1/setup/steps/people': () =>
        new Promise<Response>((resolve) => {
          answer = resolve;
        }),
    });
    renderAt(adminPage(), '/admin');
    await userEvent.click(await screen.findByRole('button', { name: 'Mark People done' }));
    await waitFor(() => {
      for (const b of screen.getAllByRole('button', { name: /^Mark|^Reopen/ })) {
        expect(b).toBeDisabled();
      }
    });
    answer(json(checklist(['people'])));
    expect(await screen.findByText('1 of 7 steps done')).toBeInTheDocument();
    for (const b of screen.getAllByRole('button', { name: /^Mark|^Reopen/ })) {
      expect(b).toBeEnabled();
    }
  });

  it('AC-07/a refused mark says why and leaves the step as it was', async () => {
    setLanguage('en');
    serve({
      'GET /api/v1/session': () => json(admin()),
      'GET /api/v1/setup': () => json(checklist([])),
      'PUT /api/v1/setup/steps/roles': () => apiError(403, 'forbidden'),
    });
    renderAt(adminPage(), '/admin');
    await userEvent.click(await screen.findByRole('button', { name: 'Mark Roles done' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('You are not allowed to do this.');
    expect(screen.getByText('0 of 7 steps done')).toBeInTheDocument();
    expect(rows()[4]).toHaveTextContent('Not done');
    expect(screen.getByRole('button', { name: 'Mark Roles done' })).toBeEnabled();
  });

  it('AC-07/shows loading until the checklist arrives, and no steps meanwhile', async () => {
    setLanguage('en');
    let asked = false;
    let answer: (r: Response) => void = () => undefined;
    serve({
      'GET /api/v1/session': () => json(admin()),
      'GET /api/v1/setup': () =>
        new Promise<Response>((resolve) => {
          asked = true;
          answer = resolve;
        }),
    });
    renderAt(adminPage(), '/admin');
    expect(await screen.findByText('Loading…')).toBeInTheDocument();
    expect(screen.queryAllByRole('listitem')).toHaveLength(0);
    expect(screen.queryByText(/steps done/)).not.toBeInTheDocument();
    await waitFor(() => {
      expect(asked).toBe(true);
    });
    answer(json(checklist(['tree', 'tracks', 'shift_types'])));
    expect(await screen.findByText('3 of 7 steps done')).toBeInTheDocument();
    expect(screen.queryByText('Loading…')).not.toBeInTheDocument();
  });

  it('AC-07/the checklist shows in Thai by default', async () => {
    serve({ 'GET /api/v1/session': () => json(admin()), ...fakeSetup(() => true) });
    renderAt(adminPage(), '/admin');
    expect(await screen.findByRole('heading', { name: 'ตั้งค่าโรงพยาบาล' })).toBeInTheDocument();
    expect(await screen.findByText('เสร็จแล้ว 0 จาก 7 ขั้นตอน')).toBeInTheDocument();
  });
});

describe('AC-08 the default language (QA)', () => {
  // freshBrowser is a browser that has kept no language choice, speaking
  // language only because something switched it without keeping it.
  function freshBrowser(language: 'th' | 'en') {
    localStorage.clear();
    applyDefaultLanguage(language);
    expect(i18n.language).toBe(language);
    expect(localStorage.getItem('vein.language')).toBeNull();
  }

  function org(defaultLanguage: 'th' | 'en') {
    return mockFetch({
      'GET /api/v1/org': () => json({ name: 'Wattana', slug: 'wattana', defaultLanguage }),
    });
  }

  it('AC-08/the Thai default applies to a browser that has kept no choice', async () => {
    freshBrowser('en');
    org('th');
    renderAt(<SignInScreen />, '/sign-in');
    expect(await screen.findByRole('heading', { name: 'เข้าสู่ระบบ' })).toBeInTheDocument();
    expect(document.documentElement.lang).toBe('th');
    expect(localStorage.getItem('vein.language')).toBeNull();
  });

  it('AC-08/a later change of the default reaches the same browser', async () => {
    freshBrowser('th');
    org('en');
    renderAt(<SignInScreen />, '/sign-in');
    expect(await screen.findByRole('heading', { name: 'Sign in' })).toBeInTheDocument();
    cleanup();
    org('th');
    renderAt(<SignInScreen />, '/sign-in');
    expect(await screen.findByRole('heading', { name: 'เข้าสู่ระบบ' })).toBeInTheDocument();
    expect(localStorage.getItem('vein.language')).toBeNull();
  });

  it("AC-08/this browser's own choice wins over the default, and the switch still works", async () => {
    setLanguage('en');
    org('th');
    renderAt(<SignInScreen />, '/sign-in');
    expect(await screen.findByText('Wattana')).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Sign in' })).toBeInTheDocument();
    expect(document.documentElement.lang).toBe('en');
    await userEvent.click(screen.getByRole('button', { name: 'ไทย' }));
    expect(await screen.findByRole('heading', { name: 'เข้าสู่ระบบ' })).toBeInTheDocument();
    expect(localStorage.getItem('vein.language')).toBe('th');
  });
});

describe('AC-07 ?next= through sign-in (QA)', () => {
  const ORIGIN = 'https://wattana.vein.example';

  it('AC-07/a next of this app, with its query, is kept as is', () => {
    for (const next of ['/admin', '/link-line?result=failed', '/admin/people?q=a%2Fb']) {
      expect(safeNext(next)).toBe(next);
    }
  });

  it('AC-07/no next can leave this origin, however it is spelled', () => {
    const hostile = [
      'https://evil.example/',
      '//evil.example/',
      '/\\evil.example',
      'javascript:alert(1)',
      '',
      ' //evil.example',
      // Browsers drop tabs and newlines from a URL before reading it, so
      // these read as //evil.example and /\evil.example.
      '/\t/evil.example',
      '/\n/evil.example',
      '/\r/evil.example',
      '\t//evil.example',
      '/\t\\evil.example',
    ];
    const leaks = hostile.filter((next) => new URL(safeNext(next), ORIGIN).origin !== ORIGIN);
    expect(leaks).toEqual([]);
  });

  it('AC-07/sign-in with a next naming another site goes home', async () => {
    setLanguage('en');
    serve({ 'POST /api/v1/session': () => json(session()) });
    renderAt(<SignInScreen />, `/sign-in?next=${encodeURIComponent('https://evil.example/')}`);
    await signIn('A0001');
    await arriveAt('/');
  });

  it('AC-07/a person who must still set a password goes there, not to next', async () => {
    setLanguage('en');
    serve({ 'POST /api/v1/session': () => json(session({ passwordSet: false })) });
    renderAt(<SignInScreen />, '/sign-in?next=%2Fadmin');
    await signIn('A0001');
    await arriveAt('/set-password');
  });
});

describe('AC-07 signing in forgets what was loaded for someone else (QA)', () => {
  const ORG = { name: 'Wattana', slug: 'wattana', defaultLanguage: 'th' };
  const B = { id: '0b5f7f2b-0000-4c47-9d1a-6f1c2a526a0e', staffId: 'B0002', name: 'B' };

  function renderSignIn(before: Session | null | undefined, answer: Session) {
    setLanguage('en');
    mockFetch({
      'GET /api/v1/org': () => json(ORG),
      'POST /api/v1/session': () => json(answer),
    });
    const client = newQueryClient();
    client.setQueryData(keys.org, ORG);
    if (before !== undefined) {
      client.setQueryData(keys.session, before);
    }
    client.setQueryData(['setup'], checklist(['tree']));
    client.setQueryData(['people', 'list'], [{ id: 'x' }]);
    render(
      <QueryClientProvider client={client}>
        <SignInScreen />
      </QueryClientProvider>,
    );
    return client;
  }

  it("AC-07/another person's sign-in forgets every query but the organisation and the session", async () => {
    const client = renderSignIn(admin(), session({ person: B }));
    await signIn('B0002');
    await arriveAt('/');
    expect(client.getQueryData(['setup'])).toBeUndefined();
    expect(client.getQueryData(['people', 'list'])).toBeUndefined();
    expect(client.getQueryData(keys.org)).toEqual(ORG);
    expect(client.getQueryData<Session>(keys.session)?.person.id).toBe(B.id);
  });

  it('AC-07/a cache that cannot say whose its data is is forgotten too', async () => {
    const client = renderSignIn(undefined, admin());
    await signIn('A0001');
    await arriveAt('/');
    expect(client.getQueryData(['setup'])).toBeUndefined();
    expect(client.getQueryData(['people', 'list'])).toBeUndefined();
    expect(client.getQueryData(keys.org)).toEqual(ORG);
  });

  it('AC-07/the same person signing in again keeps what was loaded', async () => {
    const client = renderSignIn(admin(), admin());
    await signIn('A0001');
    await arriveAt('/');
    expect(client.getQueryData(['setup'])).toEqual(checklist(['tree']));
  });
});
