import { redirect } from '@sveltejs/kit';
import type { PageLoad } from './$types';
import { resolve } from '$app/paths';
import { createApiClient } from '#lib/api.ts';
import { FEED_PAGE_SIZE } from '#lib/types.ts';

export const load: PageLoad = async ({ parent, fetch }) => {
	const { user } = await parent();
	if (!user) redirect(303, resolve('/login'));
	const feed = await createApiClient(fetch).feed.get(1, FEED_PAGE_SIZE);
	return { user, feed };
};
