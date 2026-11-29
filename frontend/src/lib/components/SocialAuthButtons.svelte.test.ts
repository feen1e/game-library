import { page } from 'vitest/browser';
import { describe, expect, it } from 'vitest';
import { render } from 'vitest-browser-svelte';
import SocialAuthButtons from './SocialAuthButtons.svelte';

describe('SocialAuthButtons.svelte', () => {
	it('links to the Steam and Google login endpoints outside the SvelteKit router', async () => {
		render(SocialAuthButtons);

		const steam = page.getByRole('link', { name: 'Continue with Steam' });
		const google = page.getByRole('link', { name: 'Continue with Google' });

		await expect.element(steam).toHaveAttribute('href', '/api/v1/auth/steam');
		await expect.element(google).toHaveAttribute('href', '/api/v1/auth/google');
		await expect.element(steam).toHaveAttribute('rel', 'external');
		await expect.element(google).toHaveAttribute('rel', 'external');
	});

	it('uses a custom label', async () => {
		render(SocialAuthButtons, { label: 'Link' });

		await expect.element(page.getByRole('link', { name: 'Link Steam' })).toBeInTheDocument();
		await expect.element(page.getByRole('link', { name: 'Link Google' })).toBeInTheDocument();
	});
});
