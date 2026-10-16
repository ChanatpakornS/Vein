import createClient from 'openapi-fetch';
import type { components, paths } from './schema';

export type Org = components['schemas']['Org'];
export type Session = components['schemas']['Session'];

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

// A Result is what the client returns for a call.
type Result<T> = { data?: T; error?: unknown; response: Response };

// unwrap returns a call's data, or throws its refusal as an ApiError. A
// reply is a success by its status, so a 2xx without the body the call
// promises is an ApiError too ('unknown'); calls answered with no body use
// unwrapEmpty.
export function unwrap<T>(result: Result<T>): T {
  if (!result.response.ok) {
    throw toApiError(result.response, result.error);
  }
  if (result.data === undefined) {
    throw new ApiError(result.response.status, 'unknown');
  }
  return result.data;
}

// unwrapEmpty checks a call answered with no body, such as sign-out's 204,
// and throws its refusal as an ApiError.
export function unwrapEmpty(result: Result<unknown>): void {
  if (!result.response.ok) {
    throw toApiError(result.response, result.error);
  }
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
