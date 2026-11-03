import { createApiClient } from '#lib/api.ts';
import { redirect } from '@sveltejs/kit';
import { resolve } from '$app/paths';
import type { PageLoad } from '../$types';

export const load: PageLoad = async ({ parent, fetch }) => {
	const { user } = await parent();
	if (!user) redirect(303, resolve('/login'));
	const reviews = await createApiClient(fetch).profile.getMyReviews();
	return { user, reviews };
};
