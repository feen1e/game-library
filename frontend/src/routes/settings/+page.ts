import { redirect } from '@sveltejs/kit';
import type { PageLoad } from './$types';
import { resolve } from '$app/paths';
import { createApiClient } from '#lib/api.ts';

export const load: PageLoad = async ({ parent, fetch, depends }) => {
	const { user } = await parent();
	if (!user) {
		throw redirect(302, resolve('/login'));
	}

	depends('app:settings');
	const client = createApiClient(fetch);
	const authInfo = await client.profile.getMyAuthInfo();
	return { user, authInfo };
};
