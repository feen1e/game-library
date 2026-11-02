import { error } from '@sveltejs/kit';
import { createApiClient, ApiError } from '#lib/api.ts';
import type { PageLoad } from './$types';
import type { UserGameLog } from '#lib/types.ts';

export const load: PageLoad = async ({ params, parent, fetch, depends }) => {
	const gameId = Number(params.id);
	if (!Number.isInteger(gameId) || gameId <= 0) {
		throw error(400, 'Invalid game ID');
	}

	depends(`app:game:${gameId}`);

	const { user } = await parent();
	const client = createApiClient(fetch);

	try {
		const myLogPromise: Promise<UserGameLog | null> = user
			? client.logs.getMine(gameId).catch((err) => {
					if (err instanceof ApiError && err.status === 404) {
						return null;
					}
					return null;
				})
			: Promise.resolve(null);

		const [game, ratings, initialReviews, myLog] = await Promise.all([
			client.games.getById(gameId),
			client.reviews.getRatings(gameId),
			client.reviews.getForGame(gameId, { sort: 'kudos', page: 1, limit: 20 }),
			myLogPromise
		]);

		// console.log(initialReviews);

		return {
			gameId,
			user,
			game,
			ratings,
			initialReviews,
			myLog
		};
	} catch (err) {
		if (err instanceof ApiError && err.status === 404) {
			throw error(404, 'Game not found');
		}
		throw error(500, 'Failed to load game details');
	}
};
