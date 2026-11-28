import { page } from 'vitest/browser';
import { describe, expect, it } from 'vitest';
import { render } from 'vitest-browser-svelte';
import ListCard from './ListCard.svelte';
import type { ListSummary } from '#lib/types.ts';

function list(overrides: Partial<ListSummary> = {}): ListSummary {
	return {
		id: 'list-1',
		title: 'Best co-op games',
		description: 'Games to play with friends',
		game_count: 3,
		created_at: '2026-11-01T12:00:00Z',
		updated_at: '2026-11-07T12:00:00Z',
		...overrides
	};
}

describe('ListCard.svelte', () => {
	it('links to the list and shows its title, description and game count', async () => {
		render(ListCard, { list: list() });

		await expect.element(page.getByRole('link')).toHaveAttribute('href', '/lists/list-1');
		await expect
			.element(page.getByRole('heading', { name: 'Best co-op games' }))
			.toBeInTheDocument();
		await expect.element(page.getByText('Games to play with friends')).toBeInTheDocument();
		await expect.element(page.getByText('3 games')).toBeInTheDocument();
	});

	it('uses the singular form and a placeholder for a list without a description', async () => {
		render(ListCard, { list: list({ description: '', game_count: 1 }) });

		await expect.element(page.getByText('1 game', { exact: true })).toBeInTheDocument();
		await expect.element(page.getByText('No description')).toBeInTheDocument();
	});
});
