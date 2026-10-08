import { vi } from 'vitest';

// A Reply answers one request.
export type Reply = (request: Request) => Response | Promise<Response>;

// json is a JSON response.
export function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

// apiError is the API's refusal with code.
export function apiError(status: number, code: string, params?: Record<string, unknown>): Response {
  return json({ error: params ? { code, params } : { code } }, status);
}

// mockFetch replaces fetch for the test with replies keyed by method and
// path, such as 'GET /api/v1/org', and returns the requests it got, with
// their bodies read. A request with no reply fails the test.
export function mockFetch(
  replies: Record<string, Reply>,
): { method: string; path: string; body: unknown }[] {
  const seen: { method: string; path: string; body: unknown }[] = [];
  vi.stubGlobal(
    'fetch',
    vi.fn(async (request: Request) => {
      const path = new URL(request.url).pathname;
      const key = `${request.method} ${path}`;
      const text = await request.clone().text();
      seen.push({
        method: request.method,
        path,
        body: text ? (JSON.parse(text) as unknown) : undefined,
      });
      const reply = replies[key];
      if (!reply) {
        throw new Error(`unexpected request ${key}`);
      }
      return reply(request);
    }),
  );
  return seen;
}
