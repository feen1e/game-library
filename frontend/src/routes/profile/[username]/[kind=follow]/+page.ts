import { ApiError, createApiClient } from '#lib/api.ts';
import { error, redirect } from '@sveltejs/kit';
import type { PageLoad } from './$types';
import { resolve } from '$app/paths';

export const load: PageLoad = async ({ params, fetch, parent }) => {
	const { user } = await parent();
	const client = createApiClient(fetch);
	const kind = params.kind as 'followers' | 'following';

	try {
		const [users, followStats] = await Promise.all([
			kind === 'followers'
				? client.profile.getFollowers(params.username, 1, 20)
				: client.profile.getFollowing(params.username, 1, 20),
			client.profile.getFollowStats(params.username)
		]);

		return {
			username: params.username,
			kind,
			users,
			followStats,
			isOwnProfile: user?.username.toLowerCase() === params.username.toLowerCase()
		};
	} catch (err) {
		if (err instanceof ApiError && err.status === 404) error(404, 'User not found');
		if (err instanceof ApiError && err.status === 401) redirect(303, resolve('/login'));
		throw err;
	}
};
