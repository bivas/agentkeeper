import { vi } from 'vitest';

export const ME_URL = '/api/me';
export const EVENTS_URL = '/api/audit/events';

export const TEST_OPERATOR = {
  name: 'Test Operator',
  email: 'test@example.com',
};

export function jsonResponse(body: unknown, status = 200): Response {
  return {
    ok: status >= 200 && status < 300,
    status,
    json: () => Promise.resolve(body),
  } as Response;
}

export function getFetchUrl(input: RequestInfo | URL): string {
  if (typeof input === 'string') {
    return input;
  }
  if (input instanceof URL) {
    return input.toString();
  }
  return input.url;
}

export function installAuditFetchStub(
  eventsResponder: (url: URL) => Response | Promise<Response> = () =>
    jsonResponse({ items: [], next_cursor: '', elapsed_ms: 0 }),
): void {
  vi.mocked(fetch).mockImplementation(async (input: RequestInfo | URL) => {
    const parsed = new URL(getFetchUrl(input), 'http://localhost');

    if (parsed.pathname === ME_URL) {
      return jsonResponse(TEST_OPERATOR);
    }

    if (parsed.pathname === EVENTS_URL) {
      return eventsResponder(parsed);
    }

    return jsonResponse({ error: 'not found' }, 404);
  });
}
