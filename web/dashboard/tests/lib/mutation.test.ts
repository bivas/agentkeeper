import { notifications } from '@mantine/notifications';
import { z } from 'zod';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { ApiError, HttpError, ValidationError } from '../../src/lib/api/errors';
import { apiMutate } from '../../src/lib/api/mutation';

const URL = '/api/widgets/1';
const ResultSchema = z.object({ id: z.string() });

function jsonResponse(body: unknown, status = 200): Response {
  return {
    ok: status >= 200 && status < 300,
    status,
    json: () => Promise.resolve(body),
  } as Response;
}

function throwingJsonResponse(status: number): Response {
  return {
    ok: status >= 200 && status < 300,
    status,
    json: () => Promise.reject(new Error('not json')),
  } as Response;
}

describe('apiMutate', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn());
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it('returns undefined for a successful response when no schema is provided', async () => {
    vi.mocked(fetch).mockResolvedValue(jsonResponse({ anything: true }));

    const result = await apiMutate(URL, { method: 'DELETE' });

    expect(result).toBeUndefined();
  });

  it('returns parsed data for a successful response with a schema', async () => {
    vi.mocked(fetch).mockResolvedValue(jsonResponse({ id: 'abc' }));

    const result = await apiMutate(URL, { method: 'POST', body: { x: 1 } }, ResultSchema);

    expect(result).toEqual({ id: 'abc' });
  });

  it('throws ApiError when the error response parses as a valid error envelope', async () => {
    vi.mocked(fetch).mockResolvedValue(
      jsonResponse({ error: 'not_found', message: 'Widget not found' }, 404),
    );

    let caught: unknown;
    try {
      await apiMutate(URL, { method: 'DELETE' });
    } catch (error) {
      caught = error;
    }

    expect(caught).toBeInstanceOf(ApiError);
    expect(caught).toMatchObject({
      status: 404,
      code: 'not_found',
      message: 'Widget not found',
    });
  });

  it('throws HttpError when the error response body does not match the error envelope', async () => {
    vi.mocked(fetch).mockResolvedValue(jsonResponse({ unexpected: 'shape' }, 500));

    await expect(apiMutate(URL, { method: 'DELETE' })).rejects.toBeInstanceOf(HttpError);
  });

  it('throws HttpError when the error response body is not valid JSON', async () => {
    vi.mocked(fetch).mockResolvedValue(throwingJsonResponse(502));

    let caught: unknown;
    try {
      await apiMutate(URL, { method: 'DELETE' });
    } catch (error) {
      caught = error;
    }

    expect(caught).toBeInstanceOf(HttpError);
    expect(caught).toMatchObject({ status: 502 });
  });

  it('throws ValidationError and notifies when a successful response fails schema validation', async () => {
    vi.mocked(fetch).mockResolvedValue(jsonResponse({ id: 42 }));
    const showSpy = vi.spyOn(notifications, 'show');
    const errorSpy = vi.spyOn(console, 'error').mockImplementation(() => {});

    await expect(apiMutate(URL, { method: 'POST' }, ResultSchema)).rejects.toBeInstanceOf(
      ValidationError,
    );

    expect(showSpy).toHaveBeenCalledWith(
      expect.objectContaining({ title: 'Validation Error', color: 'red' }),
    );
    expect(errorSpy).toHaveBeenCalled();
  });
});
