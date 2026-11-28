import { page } from 'vitest/browser';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { render } from 'vitest-browser-svelte';
import ListsView from './ListsView.svelte';
import { api, ApiError } from '#lib/api.ts';
import type { ListSummary } from '#lib/types.ts';

const { goto } = vi.hoisted(() => ({ goto: vi.fn() }));
vi.mock('$app/navigation', () => ({ goto }));

function list(id: string, title: string): ListSummary {
	return {
		id,
		title,
		description: '',
		game_count: 2,
		created_at: '2026-11-01T12:00:00Z',
		updated_at: '2026-11-07T12:00:00Z'
	};
}

describe('ListsView.svelte', () => {
	afterEach(() => {
		vi.restoreAllMocks();
		goto.mockReset();
	});

	it('shows another user’s lists without the create button', async () => {
		render(ListsView, {
			username: 'alice',
			lists: [list('a', 'Favourite RPGs'), list('b', 'Co-op nights')]
		});

		await expect.element(page.getByRole('heading', { name: /alice.s lists/ })).toBeInTheDocument();
		await expect.element(page.getByText('2 lists')).toBeInTheDocument();
		await expect
			.element(page.getByRole('link', { name: /Favourite RPGs/ }))
			.toHaveAttribute('href', '/lists/a');
		await expect.element(page.getByRole('button', { name: 'New list' })).not.toBeInTheDocument();
	});

	it('shows an empty state', async () => {
		render(ListsView, { username: 'alice', lists: [] });

		await expect.element(page.getByText('No lists yet.')).toBeInTheDocument();
		await expect.element(page.getByText(/alice hasn.t created any lists yet/)).toBeInTheDocument();
	});

	it('creates a list and opens it', async () => {
		const create = vi
			.spyOn(api.lists, 'create')
			.mockResolvedValue({ ...list('new-id', 'Short games'), game_count: 0 });
		render(ListsView, { username: 'alice', lists: [], isOwnProfile: true });

		await page.getByRole('button', { name: 'New list' }).click();
		const submit = page.getByRole('button', { name: 'Create list' });
		await expect.element(submit).toBeDisabled();

		await page.getByLabelText('Title').fill('  Short games  ');
		await page.getByLabelText('Description (optional)').fill('Under 5 hours');
		await submit.click();

		expect(create).toHaveBeenCalledWith({ title: 'Short games', description: 'Under 5 hours' });
		await vi.waitFor(() => expect(goto).toHaveBeenCalledWith('/lists/new-id'));
	});

	it('shows the API error when creating a list fails', async () => {
		vi.spyOn(api.lists, 'create').mockRejectedValue(new ApiError(400, 'Title is too long'));
		render(ListsView, { username: 'alice', lists: [], isOwnProfile: true });

		await page.getByRole('button', { name: 'New list' }).click();
		await page.getByLabelText('Title').fill('Short games');
		await page.getByRole('button', { name: 'Create list' }).click();

		await expect.element(page.getByRole('alert')).toHaveTextContent('Title is too long');
		await expect.element(page.getByRole('button', { name: 'Create list' })).toBeEnabled();
		expect(goto).not.toHaveBeenCalled();
	});
});
