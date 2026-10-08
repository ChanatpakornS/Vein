import createClient from 'openapi-fetch';
import type { components, paths } from './schema';

export type Org = components['schemas']['Org'];

// origin is this page's origin. `pnpm build` renders every page in Node,
// where there is no window and no request is sent, so any origin will do
// there.
const origin = typeof window === 'undefined' ? 'http://localhost' : window.location.origin;

// api calls the Vein API on this page's own origin, so the session cookie
// goes with every call and no CORS is needed (decision A0). It looks fetch
// up on each call, so tests can replace it.
export const api = createClient<paths>({
  baseUrl: `${origin}/api/v1`,
  fetch: (request) => globalThis.fetch(request),
});

// ApiError is a refusal from the API: its status, and the code and
// parameters the app translates with t('error.' + code, params).
export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly params: Record<string, unknown>;

  constructor(status: number, code: string, params: Record<string, unknown> = {}) {
    super(code);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.params = params;
  }
}

// unwrap returns a call's data, or throws its refusal as an ApiError.
export function unwrap<T>(result: { data?: T; error?: unknown; response: Response }): T {
  if (result.data !== undefined) {
    return result.data;
  }
  throw toApiError(result.response, result.error);
}

// toApiError reads the API's error body, {"error":{"code","params"}}.
export function toApiError(response: Response, body: unknown): ApiError {
  if (typeof body === 'object' && body !== null && 'error' in body) {
    const { error } = body;
    if (
      typeof error === 'object' &&
      error !== null &&
      'code' in error &&
      typeof error.code === 'string'
    ) {
      const params =
        'params' in error && typeof error.params === 'object' && error.params !== null
          ? (error.params as Record<string, unknown>)
          : {};
      return new ApiError(response.status, error.code, params);
    }
  }
  return new ApiError(response.status, 'unknown');
}
