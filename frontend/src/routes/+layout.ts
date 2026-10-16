import { createApiClient, ApiError } from '#lib/api.ts';
import type { LayoutLoad } from './$types';

export const load: LayoutLoad = async ({ fetch, depends }) => {
	depends('app:auth');

	const client = createApiClient(fetch);

	try {
		const user = await client.profile.getMe();
		return { user };
	} catch (err) {
		if (err instanceof ApiError && err.status === 401) {
			return { user: null };
		}

		console.error('Failed to load user session: ', err);
		return { user: null };
	}
};
