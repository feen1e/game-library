import { page, userEvent } from 'vitest/browser';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { render } from 'vitest-browser-svelte';
import AddToListButton from './AddToListButton.svelte';
import { api, ApiError } from '#lib/api.ts';
import type { ListSummary } from '#lib/types.ts';

function list(id: string, title: string, containsGame: boolean, gameCount = 2): ListSummary {
	return {
		id,
		title,
		description: '',
		game_count: gameCount,
		created_at: '2026-11-01T12:00:00Z',
		updated_at: '2026-11-07T12:00:00Z',
		contains_game: containsGame
	};
}

const openButton = () => page.getByRole('button', { name: 'Add to list' });
const listButton = (title: string) => page.getByRole('button', { name: new RegExp(title) });

describe('AddToListButton.svelte', () => {
	afterEach(() => {
		vi.restoreAllMocks();
	});

	it('loads the user’s lists with their membership when opened', async () => {
		const getMyLists = vi
			.spyOn(api.profile, 'getMyLists')
			.mockResolvedValue([list('a', 'RPGs', true), list('b', 'Co-op', false)]);
		render(AddToListButton, { gameId: 220 });

		await openButton().click();

		expect(getMyLists).toHaveBeenCalledWith(220);
		await expect.element(openButton()).toHaveAttribute('aria-expanded', 'true');
		await expect.element(listButton('RPGs')).toHaveAttribute('aria-pressed', 'true');
		await expect.element(listButton('Co-op')).toHaveAttribute('aria-pressed', 'false');
	});

	it('adds the game to a list and removes it again', async () => {
		vi.spyOn(api.profile, 'getMyLists').mockResolvedValue([list('b', 'Co-op', false, 1)]);
		const addGame = vi.spyOn(api.lists, 'addGame').mockResolvedValue({ message: 'ok' });
		const removeGame = vi.spyOn(api.lists, 'removeGame').mockResolvedValue({ message: 'ok' });
		render(AddToListButton, { gameId: 220 });

		await openButton().click();
		await listButton('Co-op').click();

		expect(addGame).toHaveBeenCalledWith('b', 220);
		await expect.element(listButton('Co-op')).toHaveAttribute('aria-pressed', 'true');
		await expect.element(listButton('Co-op')).toHaveTextContent('2 games');

		await listButton('Co-op').click();

		expect(removeGame).toHaveBeenCalledWith('b', 220);
		await expect.element(listButton('Co-op')).toHaveAttribute('aria-pressed', 'false');
		await expect.element(listButton('Co-op')).toHaveTextContent('1 game');
	});

	it('creates a new list that already contains the game', async () => {
		vi.spyOn(api.profile, 'getMyLists').mockResolvedValue([]);
		const create = vi
			.spyOn(api.lists, 'create')
			.mockResolvedValue(list('new', 'Short games', false, 0));
		const addGame = vi.spyOn(api.lists, 'addGame').mockResolvedValue({ message: 'ok' });
		render(AddToListButton, { gameId: 220 });

		await openButton().click();
		await expect.element(page.getByText(/don.t have any lists yet/)).toBeInTheDocument();

		await page.getByRole('textbox', { name: 'New list title' }).fill('Short games');
		await page.getByRole('button', { name: 'Create' }).click();

		expect(create).toHaveBeenCalledWith({ title: 'Short games', description: '' });
		await vi.waitFor(() => expect(addGame).toHaveBeenCalledWith('new', 220));
		await expect.element(listButton('Short games')).toHaveAttribute('aria-pressed', 'true');
		await expect.element(page.getByRole('textbox', { name: 'New list title' })).toHaveValue('');
	});

	it('keeps the membership unchanged and shows the error when the API call fails', async () => {
		vi.spyOn(api.profile, 'getMyLists').mockResolvedValue([list('b', 'Co-op', false)]);
		vi.spyOn(api.lists, 'addGame').mockRejectedValue(new ApiError(404, 'List not found'));
		render(AddToListButton, { gameId: 220 });

		await openButton().click();
		await listButton('Co-op').click();

		await expect.element(page.getByRole('alert')).toHaveTextContent('List not found');
		await expect.element(listButton('Co-op')).toHaveAttribute('aria-pressed', 'false');
	});

	it('closes with the Escape key', async () => {
		vi.spyOn(api.profile, 'getMyLists').mockResolvedValue([list('a', 'RPGs', true)]);
		render(AddToListButton, { gameId: 220 });

		await openButton().click();
		await expect.element(page.getByRole('heading', { name: 'Your lists' })).toBeInTheDocument();

		await userEvent.keyboard('{Escape}');

		await expect.element(page.getByRole('heading', { name: 'Your lists' })).not.toBeInTheDocument();
		await expect.element(openButton()).toHaveAttribute('aria-expanded', 'false');
	});
});
