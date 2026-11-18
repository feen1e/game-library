import { describe, expect, it } from 'vitest';
import { canUnlinkProvider } from './accounts';

describe('canUnlinkProvider', () => {
	it('allows unlinking when the user has a password', () => {
		expect(canUnlinkProvider({ has_password: true, linked_providers: ['steam'] })).toBe(true);
	});

	it('allows unlinking when another provider remains', () => {
		expect(canUnlinkProvider({ has_password: false, linked_providers: ['steam', 'google'] })).toBe(
			true
		);
	});

	it('refuses to remove the only sign-in method', () => {
		expect(canUnlinkProvider({ has_password: false, linked_providers: ['google'] })).toBe(false);
	});
});
