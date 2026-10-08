import { apiError, json, mockFetch } from '../test/fetch';
import { ApiError, api, unwrap, unwrapEmpty } from './client';

describe('reading the API’s replies', () => {
  it('unwrap returns the data of a 2xx', async () => {
    mockFetch({ 'GET /api/v1/org': () => json({ name: 'Wattana Hospital', slug: 'wattana' }) });
    expect(unwrap(await api.GET('/org'))).toEqual({ name: 'Wattana Hospital', slug: 'wattana' });
  });

  it('unwrap throws a refusal as an ApiError with its code', async () => {
    mockFetch({ 'GET /api/v1/org': () => apiError(404, 'not_found') });
    const result = await api.GET('/org');
    expect(() => unwrap(result)).toThrow(new ApiError(404, 'not_found'));
  });

  it('unwrap throws a 5xx with no API error body as unknown', async () => {
    mockFetch({ 'GET /api/v1/org': () => new Response('bad gateway', { status: 502 }) });
    const result = await api.GET('/org');
    expect(() => unwrap(result)).toThrow(ApiError);
    try {
      unwrap(result);
    } catch (error) {
      expect(error).toMatchObject({ status: 502, code: 'unknown' });
    }
  });

  it('unwrapEmpty accepts a 204 with no body', async () => {
    mockFetch({ 'DELETE /api/v1/session': () => new Response(null, { status: 204 }) });
    const result = await api.DELETE('/session');
    expect(() => {
      unwrapEmpty(result);
    }).not.toThrow();
  });

  it('unwrapEmpty throws a refusal as an ApiError', async () => {
    mockFetch({ 'DELETE /api/v1/session': () => apiError(403, 'bad_origin') });
    const result = await api.DELETE('/session');
    expect(() => {
      unwrapEmpty(result);
    }).toThrow(new ApiError(403, 'bad_origin'));
  });
});
