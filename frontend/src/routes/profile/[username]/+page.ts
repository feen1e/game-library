import { error } from '@sveltejs/kit';
import { createApiClient, ApiError } from '#lib/api.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ params, parent, fetch }) => {
	const { user: currentUser } = await parent();
	const client = createApiClient(fetch);

	try {
		const [stats, library] = await Promise.all([
			client.profile.getByUsername(params.username),
			client.profile.getLibraryByUsername(params.username)
		]);

		const isOwnProfile = currentUser?.username === stats.username;

		return {
			stats,
			library,
			isOwnProfile
		};
	} catch (err) {
		if (err instanceof ApiError && err.status === 404) {
			throw error(404, `User "${params.username}" not found`);
		}
		throw error(500, 'Failed to load user profile');
	}
};
