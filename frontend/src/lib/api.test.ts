import { describe, expect, it, vi } from 'vitest';
import { ApiError, createApiClient, libraryQueryString } from './api';

function jsonResponse(body: unknown, status = 200) {
	return new Response(JSON.stringify(body), {
		status,
		headers: { 'content-type': 'application/json' }
	});
}

function mockFetch(response: Response | (() => Response)) {
	return vi.fn<typeof fetch>(async () =>
		typeof response === 'function' ? response() : response.clone()
	);
}

function lastCall(fetchMock: ReturnType<typeof mockFetch>) {
	const [url, init] = fetchMock.mock.calls.at(-1)!;
	return { url: String(url), init: init ?? {} };
}

describe('createApiClient', () => {
	it('prefixes paths with /api/v1 and returns the parsed JSON body', async () => {
		const fetchMock = mockFetch(jsonResponse({ username: 'tester' }));
		const client = createApiClient(fetchMock);

		const me = await client.profile.getMe();

		expect(me).toEqual({ username: 'tester' });
		expect(lastCall(fetchMock).url).toBe('/api/v1/me');
	});

	it('sends a JSON body with the content type header', async () => {
		const fetchMock = mockFetch(jsonResponse({ message: 'ok' }));
		const client = createApiClient(fetchMock);

		await client.auth.login({ identifier: 'tester', password: 'secret' });

		const { url, init } = lastCall(fetchMock);
		expect(url).toBe('/api/v1/auth/login');
		expect(init.method).toBe('POST');
		expect(new Headers(init.headers).get('Content-Type')).toBe('application/json');
		expect(JSON.parse(String(init.body))).toEqual({ identifier: 'tester', password: 'secret' });
	});

	it('does not set a content type for requests without a body', async () => {
		const fetchMock = mockFetch(jsonResponse({ message: 'ok' }));
		const client = createApiClient(fetchMock);

		await client.auth.unlinkProvider('steam');

		const { url, init } = lastCall(fetchMock);
		expect(url).toBe('/api/v1/me/accounts/steam');
		expect(init.method).toBe('DELETE');
		expect(new Headers(init.headers).has('Content-Type')).toBe(false);
	});

	it('throws ApiError with the message returned by the API', async () => {
		const client = createApiClient(
			mockFetch(jsonResponse({ error: 'This is your only sign-in method' }, 409))
		);

		const error = await client.auth.unlinkProvider('google').catch((err: unknown) => err);

		expect(error).toBeInstanceOf(ApiError);
		expect(error).toMatchObject({ status: 409, message: 'This is your only sign-in method' });
	});

	it('passes the rate limit message on 429 responses', async () => {
		const client = createApiClient(
			mockFetch(jsonResponse({ error: 'Too many requests. Please try again later.' }, 429))
		);

		await expect(client.auth.login({} as never)).rejects.toMatchObject({
			status: 429,
			message: 'Too many requests. Please try again later.'
		});
	});

	it('uses a generic message when the error response is not JSON', async () => {
		const client = createApiClient(mockFetch(() => new Response('Bad gateway', { status: 502 })));

		await expect(client.profile.getMe()).rejects.toMatchObject({
			status: 502,
			message: 'Request failed with status 502'
		});
	});

	it('builds library requests with filters and encodes the username', async () => {
		const fetchMock = mockFetch(jsonResponse({ games: [], total: 0, counts: {} }));
		const client = createApiClient(fetchMock);

		await client.profile.getLibraryByUsername('some user', {
			page: 2,
			limit: 48,
			status: 'playing',
			q: 'zelda',
			sort: 'title'
		});

		expect(lastCall(fetchMock).url).toBe(
			'/api/v1/profile/some%20user/library?page=2&limit=48&status=playing&q=zelda&sort=title'
		);
	});

	it('sends favorite games as an ordered list of ids', async () => {
		const fetchMock = mockFetch(jsonResponse({ message: 'ok' }));
		const client = createApiClient(fetchMock);

		await client.profile.setMyFavorites([3, 1, 2]);

		const { url, init } = lastCall(fetchMock);
		expect(url).toBe('/api/v1/me/favorites');
		expect(init.method).toBe('PUT');
		expect(JSON.parse(String(init.body))).toEqual({ game_ids: [3, 1, 2] });
	});
});

describe('libraryQueryString', () => {
	it('returns an empty string for default parameters', () => {
		expect(libraryQueryString()).toBe('');
		expect(libraryQueryString({ status: 'all', q: '   ' })).toBe('');
	});

	it('trims the search phrase and escapes special characters', () => {
		expect(libraryQueryString({ q: '  100% & more ' })).toBe('?q=100%25+%26+more');
	});
});
