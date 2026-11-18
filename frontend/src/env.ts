import { defineEnvVars } from '@sveltejs/kit/env';

export const variables = defineEnvVars({
	API_INTERNAL_URL: {
		description:
			'Address of the API used during server-side rendering, e.g. http://backend:1323 in Docker. ' +
			'When unset, the API is requested through the public address of the application.',
		schema: (value) => value || undefined
	}
});
