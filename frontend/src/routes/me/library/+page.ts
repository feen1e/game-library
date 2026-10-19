import { redirect } from '@sveltejs/kit';
import { resolve } from '$app/paths';
import { createApiClient } from '#lib/api.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ parent, fetch, depends }) => {
	const { user } = await parent();
	if (!user) {
		throw redirect(302, resolve('/login'));
	}

	depends('app:my-library');
	const client = createApiClient(fetch);
	const library = await client.profile.getMyLibrary();

	return {
		stats: user,
		library
	};
};
