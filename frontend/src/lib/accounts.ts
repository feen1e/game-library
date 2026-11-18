import type { UserAuthInfo } from './types';

// An account must keep at least one sign-in method, so a provider can be unlinked only
// when the user has a password or another linked provider
export function canUnlinkProvider(
	authInfo: Pick<UserAuthInfo, 'has_password' | 'linked_providers'>
) {
	return authInfo.has_password || authInfo.linked_providers.length > 1;
}
