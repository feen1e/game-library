import { page } from 'vitest/browser';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { render } from 'vitest-browser-svelte';
import ProfileView from './ProfileView.svelte';
import { api, ApiError } from '#lib/api.ts';
import type { FavoriteGame, UserStatsResult } from '#lib/types.ts';

// page.data.user decides whether the viewer is logged in
const appState = vi.hoisted(() => ({
	page: {
		url: new URL('https://games.example.com/profile/alice'),
		data: {} as Record<string, unknown>
	}
}));
vi.mock('$app/state', () => appState);

const stats: UserStatsResult = {
	username: 'alice',
	avatar_url: null,
	bio: 'I play RPGs.',
	total_games: 12,
	backlog_games: 5,
	playing_games: 1,
	played_games: 2,
	completed_games: 3,
	retired_games: 0,
	shelved_games: 1,
	dropped_games: 0,
	wishlist_games: 4,
	total_playtime_hours: 123.4
};

const favorites: FavoriteGame[] = [
	{ game_id: 1, title: 'Alpha Quest', cover_url: '', position: 1 },
	{ game_id: 2, title: 'Beta Run', cover_url: '', position: 2 },
	{ game_id: 3, title: 'Gamma Force', cover_url: '', position: 3 }
];

function renderProfile(props: Record<string, unknown> = {}) {
	return render(ProfileView, {
		username: 'alice',
		stats,
		followStats: { followers_count: 1, following_count: 2, is_following: false },
		favorites: [],
		recentLibrary: [],
		recentLists: [],
		recentReviews: [],
		...props
	});
}

const followButton = () => page.getByRole('button', { name: /^Follow(ing)?$/ });

function favoriteTitles() {
	return page
		.getByRole('heading', { level: 3 })
		.elements()
		.map((el) => el.textContent?.trim())
		.filter((title) => favorites.some((game) => game.title === title));
}

describe('ProfileView.svelte', () => {
	beforeEach(() => {
		appState.page.data = {};
	});

	afterEach(() => {
		vi.restoreAllMocks();
	});

	it('shows the profile, the bio and the library statistics', async () => {
		renderProfile();

		await expect
			.element(page.getByRole('heading', { name: 'alice', level: 1 }))
			.toBeInTheDocument();
		await expect.element(page.getByText('I play RPGs.')).toBeInTheDocument();
		await expect.element(page.getByText('123.4h')).toBeInTheDocument();
		await expect.element(page.getByText('1 follower', { exact: false })).toBeInTheDocument();
		await expect.element(page.getByText('No games in the library yet.')).toBeInTheDocument();
	});

	it('asks a guest to log in instead of showing the follow button', async () => {
		renderProfile();

		await expect
			.element(page.getByRole('link', { name: 'Log in to follow' }))
			.toHaveAttribute('href', '/login');
		await expect.element(followButton()).not.toBeInTheDocument();
	});

	it('follows the user and updates the follower count', async () => {
		appState.page.data = { user: { username: 'bob' } };
		const follow = vi.spyOn(api.profile, 'follow').mockResolvedValue({ message: 'ok' });
		renderProfile();

		await followButton().click();

		expect(follow).toHaveBeenCalledWith('alice');
		await expect.element(followButton()).toHaveAttribute('aria-pressed', 'true');
		await expect.element(followButton()).toHaveTextContent('Following');
		await expect.element(page.getByText('2 followers', { exact: false })).toBeInTheDocument();
	});

	it('rolls the follow back and shows the error when the API call fails', async () => {
		appState.page.data = { user: { username: 'bob' } };
		vi.spyOn(api.profile, 'follow').mockRejectedValue(new ApiError(429, 'Too many requests'));
		renderProfile();

		await followButton().click();

		await expect.element(page.getByRole('alert')).toHaveTextContent('Too many requests');
		await expect.element(followButton()).toHaveAttribute('aria-pressed', 'false');
		await expect.element(page.getByText('1 follower', { exact: false })).toBeInTheDocument();
	});

	it('lets the owner reorder and remove favorite games', async () => {
		const setFavorites = vi
			.spyOn(api.profile, 'setMyFavorites')
			.mockResolvedValue({ message: 'ok' });
		renderProfile({ favorites, isOwnProfile: true });

		await expect.element(page.getByRole('link', { name: /Edit profile/ })).toBeInTheDocument();
		await expect
			.element(page.getByRole('button', { name: 'Move Alpha Quest left' }))
			.toBeDisabled();

		await page.getByRole('button', { name: 'Move Alpha Quest right' }).click();

		expect(setFavorites).toHaveBeenLastCalledWith([2, 1, 3]);
		await vi.waitFor(() =>
			expect(favoriteTitles()).toEqual(['Beta Run', 'Alpha Quest', 'Gamma Force'])
		);

		await page.getByRole('button', { name: 'Remove' }).last().click();

		expect(setFavorites).toHaveBeenLastCalledWith([2, 1]);
		await vi.waitFor(() => expect(favoriteTitles()).toEqual(['Beta Run', 'Alpha Quest']));
	});

	it('restores the previous order when saving the favorites fails', async () => {
		vi.spyOn(api.profile, 'setMyFavorites').mockRejectedValue(new ApiError(500, 'Server error'));
		renderProfile({ favorites, isOwnProfile: true });

		await page.getByRole('button', { name: 'Move Alpha Quest right' }).click();

		await expect.element(page.getByRole('alert')).toHaveTextContent('Server error');
		expect(favoriteTitles()).toEqual(['Alpha Quest', 'Beta Run', 'Gamma Force']);
	});

	it('shows favorites to visitors without the editing controls', async () => {
		renderProfile({ favorites });

		await expect.element(page.getByText('Favorite games')).toBeInTheDocument();
		await expect.element(page.getByRole('button', { name: 'Remove' })).not.toBeInTheDocument();
	});
});
