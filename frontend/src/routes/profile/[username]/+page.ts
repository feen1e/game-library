import { error, redirect } from '@sveltejs/kit';
import { resolve } from '$app/paths';
import { createApiClient, ApiError } from '#lib/api.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ params, fetch, parent, depends }) => {
	depends(`app:profile:${params.username}`);

	const { user } = await parent();
	const client = createApiClient(fetch);
	const username = params.username;

	try {
		const [stats, followStats, favorites, recentLibrary, recentLists, recentReviews] =
			await Promise.all([
				client.profile.getByUsername(username),
				client.profile.getFollowStats(username),
				client.profile.getFavorites(username),
				client.profile.getRecentLibrary(username),
				client.profile.getRecentLists(username),
				client.profile.getRecentReviews(username)
			]);

		return {
			username: stats.username,
			stats,
			followStats,
			favorites,
			recentLibrary,
			recentLists,
			recentReviews,
			isOwnProfile: user?.username.toLowerCase() === stats.username.toLowerCase()
		};
	} catch (err) {
		if (err instanceof ApiError) {
			if (err.status === 404) error(404, 'User not found');
			if (err.status === 401) redirect(303, resolve('/login'));
		}
		throw err;
	}
};
