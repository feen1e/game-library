import { defineParams } from '@sveltejs/kit/params';

export const params = defineParams({
	follow(param) {
		return param === 'followers' || param === 'following' ? param : undefined;
	}
});
