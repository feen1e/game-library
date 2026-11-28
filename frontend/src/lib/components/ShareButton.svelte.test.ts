import { page } from 'vitest/browser';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { render } from 'vitest-browser-svelte';
import ShareButton from './ShareButton.svelte';

vi.mock('$app/state', () => ({
	page: { url: new URL('https://games.example.com/profile/alice'), data: {} }
}));

describe('ShareButton.svelte', () => {
	afterEach(() => {
		vi.restoreAllMocks();
	});

	it('copies the absolute link to the clipboard and confirms it', async () => {
		const writeText = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue();
		render(ShareButton, { path: '/profile/alice', label: 'Share profile' });

		await page.getByRole('button', { name: 'Share profile' }).click();

		expect(writeText).toHaveBeenCalledWith('https://games.example.com/profile/alice');
		await expect.element(page.getByRole('button', { name: 'Link copied!' })).toBeInTheDocument();
	});

	it('shows the link for manual copying when the clipboard is unavailable', async () => {
		vi.spyOn(navigator.clipboard, 'writeText').mockRejectedValue(new Error('denied'));
		render(ShareButton, { path: '/lists/list-1' });

		await page.getByRole('button', { name: 'Share' }).click();

		await expect
			.element(page.getByRole('textbox', { name: 'Link' }))
			.toHaveValue('https://games.example.com/lists/list-1');
		await expect.element(page.getByText(/Couldn.t copy automatically/)).toBeInTheDocument();
	});
});
