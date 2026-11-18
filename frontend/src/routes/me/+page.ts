import { redirect } from '@sveltejs/kit';
import { resolve } from '$app/paths';
import { createApiClient } from '#lib/api.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent, fetch, depends }) => {
	const { user } = await parent();
	if (!user) redirect(303, resolve('/login'));

	depends('app:me');
	const client = createApiClient(fetch);
	const [followStats, favorites, recentLibrary, recentLists, recentReviews] = await Promise.all([
		client.profile.getMyFollowStats(),
		client.profile.getMyFavorites(),
		client.profile.getMyRecentLibrary(),
		client.profile.getMyRecentLists(),
		client.profile.getMyRecentReviews()
	]);

	return { user, followStats, favorites, recentLibrary, recentLists, recentReviews };
};
