import { page } from 'vitest/browser';
import { describe, expect, it } from 'vitest';
import { render } from 'vitest-browser-svelte';
import GameCoverCard from './GameCoverCard.svelte';

describe('GameCoverCard.svelte', () => {
	it('links to the game page and shows the cover, subtitle and badge', async () => {
		render(GameCoverCard, {
			id: 42,
			title: 'Half-Life 2',
			coverUrl: 'https://images.example.com/hl2.jpg',
			subtitle: '2004',
			badge: '★ 9'
		});

		await expect.element(page.getByRole('link')).toHaveAttribute('href', '/games/42');
		await expect
			.element(page.getByRole('img', { name: 'Half-Life 2' }))
			.toHaveAttribute('src', 'https://images.example.com/hl2.jpg');
		await expect.element(page.getByRole('heading', { name: 'Half-Life 2' })).toBeInTheDocument();
		await expect.element(page.getByText('2004')).toBeInTheDocument();
		await expect.element(page.getByText('★ 9')).toBeInTheDocument();
	});

	it('shows the title as a placeholder when the game has no cover', async () => {
		render(GameCoverCard, { id: 7, title: 'Obscure Game' });

		await expect.element(page.getByRole('img')).not.toBeInTheDocument();
		// once in the placeholder and once in the heading
		expect(page.getByText('Obscure Game').elements()).toHaveLength(2);
	});
});
