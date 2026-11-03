import { ApiError, createApiClient } from '#lib/api.ts';
import { error, redirect } from '@sveltejs/kit';
import type { PageLoad } from './$types';
import { resolve } from '$app/paths';

export const load: PageLoad = async ({ params, fetch, parent }) => {
	const { user } = await parent();
	const client = createApiClient(fetch);
	const kind = params.kind as 'followers' | 'following';

	if (!user) redirect(303, resolve('/login'));

	try {
		const [users, followStats] = await Promise.all([
			kind === 'followers'
				? client.profile.getMyFollowers(1, 20)
				: client.profile.getMyFollowing(1, 20),
			client.profile.getMyFollowStats()
		]);

		return {
			username: user.username,
			kind,
			users,
			followStats,
			isOwnProfile: true
		};
	} catch (err) {
		if (err instanceof ApiError && err.status === 404) error(404, 'User not found');
		if (err instanceof ApiError && err.status === 401) redirect(303, resolve('/login'));
		throw err;
	}
};
