import { ApiError, createApiClient } from '#lib/api.ts';
import { error, redirect } from '@sveltejs/kit';
import { resolve } from '$app/paths';
import type { PageLoad } from '../$types';

export const load: PageLoad = async ({ parent, params, fetch }) => {
	const { user } = await parent();
	try {
		const lists = await createApiClient(fetch).profile.getLists(params.username);
		return {
			username: params.username,
			lists,
			isOwnProfile: user?.username.toLowerCase() === params.username.toLowerCase()
		};
	} catch (err) {
		if (err instanceof ApiError && err.status === 404) error(404, 'User not found');
		if (err instanceof ApiError && err.status === 401) redirect(303, resolve('/login'));
		throw err;
	}
};
