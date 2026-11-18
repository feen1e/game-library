import { page } from 'vitest/browser';
import { describe, expect, it, vi } from 'vitest';
import { render } from 'vitest-browser-svelte';
import LibraryView from './LibraryView.svelte';
import { ApiError } from '#lib/api.ts';
import type { LibraryGameResult, LibraryPageResult, LibraryQuery, LogStatus } from '#lib/types.ts';

function game(id: number, title: string, status: LogStatus = 'backlog'): LibraryGameResult {
	return {
		game_id: id,
		title,
		cover_url: '',
		status,
		playtime: 0,
		updated_at: '2026-11-07T12:00:00Z'
	};
}

function pageResult(games: LibraryGameResult[], total: number): LibraryPageResult {
	return {
		games,
		total,
		counts: {
			all: total,
			backlog: 2,
			playing: 1,
			played: 0,
			completed: 0,
			retired: 0,
			shelved: 0,
			dropped: 0,
			wishlist: 0
		}
	};
}

// every game card shows its title in a heading
function gameCard(title: string) {
	return page.getByRole('heading', { name: title });
}

const initialPage = pageResult([game(1, 'Alpha Quest'), game(2, 'Beta Run', 'playing')], 3);

function renderLibrary(
	loadPage: (query: LibraryQuery) => Promise<LibraryPageResult>,
	first: LibraryPageResult = initialPage,
	isOwnProfile = false
) {
	return render(LibraryView, { username: 'tester', initialPage: first, loadPage, isOwnProfile });
}

describe('LibraryView.svelte', () => {
	it('shows the first page, the totals and the status counts', async () => {
		renderLibrary(vi.fn());

		await expect.element(gameCard('Alpha Quest')).toBeInTheDocument();
		await expect.element(gameCard('Beta Run')).toBeInTheDocument();
		await expect.element(page.getByText('Showing 2 of 3 games')).toBeInTheDocument();
		await expect.element(page.getByRole('button', { name: /Backlog\s*2/ })).toBeInTheDocument();
	});

	it('appends the next page after clicking "Load more"', async () => {
		const loadPage = vi.fn(async () => pageResult([game(3, 'Gamma Strike')], 3));
		renderLibrary(loadPage);

		await page.getByRole('button', { name: 'Load more' }).click();

		await expect.element(gameCard('Gamma Strike')).toBeInTheDocument();
		await expect.element(gameCard('Alpha Quest')).toBeInTheDocument();
		await expect.element(page.getByText('Showing 3 of 3 games')).toBeInTheDocument();
		await expect.element(page.getByRole('button', { name: 'Load more' })).not.toBeInTheDocument();
		expect(loadPage).toHaveBeenCalledWith(expect.objectContaining({ page: 2, status: 'all' }));
	});

	it('loads the first page of a status when its tab is selected', async () => {
		const loadPage = vi.fn(async () => pageResult([game(5, 'Delta Drive')], 2));
		renderLibrary(loadPage);

		await page.getByRole('button', { name: /Backlog/ }).click();

		await expect.element(gameCard('Delta Drive')).toBeInTheDocument();
		await expect.element(gameCard('Alpha Quest')).not.toBeInTheDocument();
		expect(loadPage).toHaveBeenCalledWith(expect.objectContaining({ page: 1, status: 'backlog' }));
	});

	it('searches the whole library once the user stops typing', async () => {
		const loadPage = vi.fn(async () => pageResult([game(7, 'Zelda-like')], 1));
		renderLibrary(loadPage);

		await page.getByPlaceholder('Search by title...').fill('zel');

		await expect.element(gameCard('Zelda-like')).toBeInTheDocument();
		expect(loadPage).toHaveBeenCalledTimes(1);
		expect(loadPage).toHaveBeenCalledWith(expect.objectContaining({ q: 'zel', page: 1 }));
	});

	it('shows the error message when loading fails', async () => {
		const loadPage = vi.fn(async () => {
			throw new ApiError(429, 'Too many requests. Please try again later.');
		});
		renderLibrary(loadPage);

		await page.getByRole('button', { name: 'Load more' }).click();

		await expect
			.element(page.getByRole('alert'))
			.toHaveTextContent('Too many requests. Please try again later.');
		await expect.element(gameCard('Alpha Quest')).toBeInTheDocument();
	});

	it('suggests importing from Steam when the own library is empty', async () => {
		renderLibrary(vi.fn(), pageResult([], 0), true);

		await expect.element(page.getByRole('link', { name: 'Import from Steam' })).toBeInTheDocument();
	});
});
