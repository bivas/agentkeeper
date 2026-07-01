import { notifications } from '@mantine/notifications';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { z } from 'zod';

import { HttpError, ValidationError } from '../../../src/lib/api/errors';
import { apiMutate, runMutation } from '../../../src/lib/api/mutate';

const CreatedSchema = z.object({
  id: z.string().uuid(),
  displayName: z.string(),
});

const SensitiveSchema = z.object({
  id: z.string().uuid(),
  key: z.string(),
});

function jsonResponse(body: unknown, status = 200): Response {
  return {
    ok: status >= 200 && status < 300,
    status,
    json: () => Promise.resolve(body),
  } as Response;
}

function noBodyResponse(status: number): Response {
  return {
    ok: status >= 200 && status < 300,
    status,
    json: () => Promise.reject(new Error('no body')),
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

  it('POST with schema returns parsed typed value', async () => {
    const payload = {
      id: '550e8400-e29b-41d4-a716-446655440000',
      displayName: 'Acme Corp',
    };
    vi.mocked(fetch).mockResolvedValue(jsonResponse(payload, 201));

    const result = await apiMutate('/api/users', {
      method: 'POST',
      body: { displayName: 'Acme Corp' },
      schema: CreatedSchema,
    });

    expect(result).toEqual(payload);
    expect(fetch).toHaveBeenCalledWith('/api/users', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ displayName: 'Acme Corp' }),
    });
  });

  it('DELETE 204 resolves void', async () => {
    vi.mocked(fetch).mockResolvedValue(noBodyResponse(204));

    const result = await apiMutate('/api/users/550e8400-e29b-41d4-a716-446655440000', {
      method: 'DELETE',
    });

    expect(result).toBeUndefined();
  });

  it('non-2xx with error envelope rejects with HttpError carrying message and code', async () => {
    vi.mocked(fetch).mockResolvedValue(
      jsonResponse({ error: 'validation_failed', message: 'Display name is required' }, 400),
    );

    await expect(
      apiMutate('/api/users', { method: 'POST', body: { displayName: '' } }),
    ).rejects.toSatisfy((error: unknown) => {
      expect(error).toBeInstanceOf(HttpError);
      const httpError = error as HttpError;
      expect(httpError.status).toBe(400);
      expect(httpError.message).toBe('Display name is required');
      expect(httpError.code).toBe('validation_failed');
      return true;
    });
  });

  it('non-2xx with unparseable body rejects with a generic message', async () => {
    vi.mocked(fetch).mockResolvedValue(jsonResponse({ unexpected: true }, 502));

    await expect(apiMutate('/api/users', { method: 'POST' })).rejects.toSatisfy(
      (error: unknown) => {
        expect(error).toBeInstanceOf(HttpError);
        const httpError = error as HttpError;
        expect(httpError.status).toBe(502);
        expect(httpError.message).toBe('HTTP 502 for /api/users');
        expect(httpError.code).toBeUndefined();
        return true;
      },
    );
  });

  it('sensitive:true with schema-failing response never logs the raw payload', async () => {
    const rawPayload = {
      id: 'not-a-uuid',
      key: 'super-secret-key-value',
    };
    vi.mocked(fetch).mockResolvedValue(jsonResponse(rawPayload, 201));
    const errorSpy = vi.spyOn(console, 'error').mockImplementation(() => {});

    await expect(
      apiMutate('/api/users/id/api-keys', {
        method: 'POST',
        schema: SensitiveSchema,
        sensitive: true,
      }),
    ).rejects.toBeInstanceOf(ValidationError);

    for (const call of errorSpy.mock.calls) {
      expect(call[0]).not.toEqual(rawPayload);
      expect(JSON.stringify(call)).not.toContain('super-secret-key-value');
    }
  });

  it('logs raw payload on schema failure when sensitive is unset', async () => {
    const rawPayload = { id: 'not-a-uuid', key: 'visible-key' };
    vi.mocked(fetch).mockResolvedValue(jsonResponse(rawPayload, 201));
    const errorSpy = vi.spyOn(console, 'error').mockImplementation(() => {});

    await expect(
      apiMutate('/api/users/id/api-keys', {
        method: 'POST',
        schema: SensitiveSchema,
      }),
    ).rejects.toBeInstanceOf(ValidationError);

    expect(errorSpy).toHaveBeenCalledWith(rawPayload, expect.any(Array));
  });
});

describe('runMutation', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn());
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it('success shows notification, calls revalidate and onSuccess', async () => {
    const showSpy = vi.spyOn(notifications, 'show');
    const revalidate = vi.fn().mockResolvedValue(undefined);
    const onSuccess = vi.fn();
    const run = vi.fn().mockResolvedValue({ id: 'created' });

    const outcome = await runMutation({
      action: 'register client',
      run,
      revalidate,
      successMessage: 'Client registered',
      onSuccess,
    });

    expect(outcome).toEqual({ ok: true, result: { id: 'created' } });
    expect(showSpy).toHaveBeenCalledWith(
      expect.objectContaining({ message: 'Client registered', color: 'green' }),
    );
    expect(revalidate).toHaveBeenCalledOnce();
    expect(onSuccess).toHaveBeenCalledWith({ id: 'created' });
  });

  it('failure shows red notification with envelope message and skips revalidate', async () => {
    const showSpy = vi.spyOn(notifications, 'show');
    const revalidate = vi.fn();
    const onSuccess = vi.fn();
    const run = vi.fn().mockRejectedValue(
      new HttpError(404, '/api/users/missing', 'Client not found', 'not_found'),
    );

    const outcome = await runMutation({
      action: 'delete client',
      run,
      revalidate,
      onSuccess,
    });

    expect(outcome).toEqual({
      ok: false,
      error: expect.any(HttpError),
    });
    expect(showSpy).toHaveBeenCalledWith(
      expect.objectContaining({ message: 'Client not found', color: 'red' }),
    );
    expect(revalidate).not.toHaveBeenCalled();
    expect(onSuccess).not.toHaveBeenCalled();
  });
});
