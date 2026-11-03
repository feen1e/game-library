import { ApiError, createApiClient } from '#lib/api.ts';
import { resolve } from '$app/paths';
import type { PageLoad } from '../$types';
import { error, redirect } from '@sveltejs/kit';

export const load: PageLoad = async ({ params, fetch, parent }) => {
	const { user } = await parent();
	try {
		const library = await createApiClient(fetch).profile.getLibraryByUsername(params.username);
		return {
			username: params.username,
			library,
			isOwnProfile: user?.username.toLowerCase() === params.username.toLowerCase()
		};
	} catch (err) {
		if (err instanceof ApiError && err.status === 404) error(404, 'User not found');
		if (err instanceof ApiError && err.status === 401) redirect(303, resolve('/login'));
		throw err;
	}
};
