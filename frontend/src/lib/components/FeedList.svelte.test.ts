import { page } from 'vitest/browser';
import { describe, expect, it } from 'vitest';
import { render } from 'vitest-browser-svelte';
import FeedList from './FeedList.svelte';
import type { FeedItemResult } from '#lib/types.ts';

const games = [
	{ game_id: 1, title: 'Alpha Quest', cover_url: '' },
	{ game_id: 2, title: 'Beta Run', cover_url: '' },
	{ game_id: 3, title: 'Gamma Force', cover_url: '' }
];

function libraryEvent(overrides: Partial<FeedItemResult> = {}): FeedItemResult {
	return {
		event_type: 'library',
		username: 'alice',
		status: 'completed',
		game_count: 3,
		games,
		updated_at: new Date().toISOString(),
		...overrides
	};
}

function reviewEvent(overrides: Partial<FeedItemResult> = {}): FeedItemResult {
	return {
		event_type: 'review',
		username: 'bob',
		status: 'played',
		game_count: 1,
		games: [games[0]],
		rating: 8,
		review: 'The ending surprised me.',
		contains_spoiler: false,
		updated_at: new Date().toISOString(),
		...overrides
	};
}

describe('FeedList.svelte', () => {
	it('shows the empty message when there is no activity', async () => {
		render(FeedList, { items: [], emptyMessage: 'Follow someone to see their activity.' });

		await expect
			.element(page.getByText('Follow someone to see their activity.'))
			.toBeInTheDocument();
	});

	it('groups library updates and links every game', async () => {
		render(FeedList, { items: [libraryEvent()] });

		await expect
			.element(page.getByRole('link', { name: 'alice', exact: true }))
			.toBeInTheDocument();
		await expect.element(page.getByText('logged 3 games as')).toBeInTheDocument();
		await expect.element(page.getByText('completed')).toBeInTheDocument();
		await expect.element(page.getByText('just now')).toBeInTheDocument();
		for (const game of games) {
			await expect
				.element(page.getByRole('link', { name: game.title }))
				.toHaveAttribute('href', `/games/${game.game_id}`);
		}
	});

	it('uses the singular form for a single game', async () => {
		render(FeedList, { items: [libraryEvent({ game_count: 1, games: [games[0]] })] });

		await expect.element(page.getByText('logged a game as')).toBeInTheDocument();
	});

	it('shows a review with its rating', async () => {
		render(FeedList, { items: [reviewEvent()] });

		await expect.element(page.getByText('wrote a review')).toBeInTheDocument();
		await expect.element(page.getByText('★ 8/10')).toBeInTheDocument();
		await expect.element(page.getByText('The ending surprised me.')).toBeVisible();
	});

	it('reveals only the spoiler review the reader clicked', async () => {
		render(FeedList, {
			items: [
				reviewEvent({ contains_spoiler: true }),
				reviewEvent({ username: 'carol', contains_spoiler: true })
			]
		});

		expect(page.getByRole('button', { name: 'Reveal review' }).elements()).toHaveLength(2);

		await page.getByRole('button', { name: 'Reveal review' }).first().click();

		expect(page.getByRole('button', { name: 'Reveal review' }).elements()).toHaveLength(1);
	});
});
