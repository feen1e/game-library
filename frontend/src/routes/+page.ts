import { createApiClient } from '#lib/api.ts';
import type { FeedItemResult } from '#lib/types.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch, parent, depends }) => {
	depends('app:home');
	const { user } = await parent();
	const client = createApiClient(fetch);

	const safe = <T>(promise: Promise<T[]>) =>
		promise.catch((err) => {
			console.error('Homepage section failed:', err);
			return [] as T[];
		});

	const [recentReleases, upcomingReleases, popularGames, popularReviews, feed] = await Promise.all([
		safe(client.games.getRecentReleases()),
		safe(client.games.getUpcomingReleases()),
		safe(client.games.getPopular()),
		safe(client.reviews.getPopular()),
		user ? safe(client.feed.getRecent()) : Promise.resolve([] as FeedItemResult[])
	]);

	return { user, recentReleases, upcomingReleases, popularGames, popularReviews, feed };
};
