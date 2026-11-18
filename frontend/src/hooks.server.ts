import { API_INTERNAL_URL } from '$app/env/private';
import type { Handle, HandleFetch } from '@sveltejs/kit/hooks';

export const handle: Handle = async ({ event, resolve }) => {
	const response = await resolve(event, {
		filterSerializedResponseHeaders: (name) => name === 'content-type'
	});

	return response;
};

export const handleFetch: HandleFetch = async ({ event, request, fetch }) => {
	const url = new URL(request.url);
	if (url.origin !== event.url.origin || !url.pathname.startsWith('/api/')) {
		return fetch(request);
	}

	const headers = new Headers(request.headers);

	let clientAddress: string | undefined;
	try {
		clientAddress = event.getClientAddress();
	} catch {
		// some adapters cannot determine the address (e.g. during prerendering)
	}
	if (clientAddress) {
		const forwarded = headers.get('x-forwarded-for');
		headers.set('x-forwarded-for', forwarded ? `${forwarded}, ${clientAddress}` : clientAddress);
	}

	if (!API_INTERNAL_URL) {
		return fetch(new Request(request, { headers }));
	}

	// the internal address is a different origin, so SvelteKit does not forward the cookies by itself
	const cookie = event.request.headers.get('cookie');
	if (cookie) {
		headers.set('cookie', cookie);
	}
	const body = ['GET', 'HEAD'].includes(request.method) ? undefined : await request.arrayBuffer();
	const target = new URL(url.pathname + url.search, API_INTERNAL_URL);

	return fetch(new Request(target, { method: request.method, headers, body }));
};
