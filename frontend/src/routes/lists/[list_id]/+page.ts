import { ApiError, createApiClient } from '#lib/api.ts';
import { error } from '@sveltejs/kit';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ params, fetch, parent, depends }) => {
	depends(`app:list:${params.list_id}`);
	const { user } = await parent();
	try {
		const list = await createApiClient(fetch).lists.get(params.list_id);
		return {
			list,
			isOwner: !!user && user.username.toLowerCase() === list.username.toLowerCase()
		};
	} catch (err) {
		if (err instanceof ApiError && (err.status === 404 || err.status === 400)) {
			error(404, 'List not found');
		}
		throw err;
	}
};
