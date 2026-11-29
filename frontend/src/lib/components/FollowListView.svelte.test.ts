import { page } from 'vitest/browser';
import { describe, expect, it, vi } from 'vitest';
import { render } from 'vitest-browser-svelte';
import FollowListView from './FollowListView.svelte';
import { ApiError } from '#lib/api.ts';
import { FOLLOWS_PAGE_SIZE, type FollowUserItem } from '#lib/types.ts';

const followStats = { followers_count: 25, following_count: 3, is_following: false };

function users(from: number, count: number): FollowUserItem[] {
	return Array.from({ length: count }, (_, i) => ({
		username: `user${from + i}`,
		bio: from + i === 1 ? 'Likes RPGs' : '',
		followed_at: '2026-11-07T12:00:00Z'
	}));
}

describe('FollowListView.svelte', () => {
	it('marks the current tab and shows the counts', async () => {
		render(FollowListView, {
			username: 'alice',
			kind: 'followers',
			users: users(1, 2),
			followStats,
			loadPage: vi.fn()
		});

		const followers = page.getByRole('link', { name: /Followers\s*25/ });
		const following = page.getByRole('link', { name: /Following\s*3/ });
		await expect.element(followers).toHaveAttribute('aria-current', 'page');
		await expect.element(followers).toHaveAttribute('href', '/profile/alice/followers');
		await expect.element(following).not.toHaveAttribute('aria-current');
		await expect.element(following).toHaveAttribute('href', '/profile/alice/following');
	});

	it('lists the users with links to their profiles', async () => {
		render(FollowListView, {
			username: 'alice',
			kind: 'followers',
			users: users(1, 2),
			followStats,
			loadPage: vi.fn()
		});

		await expect
			.element(page.getByRole('link', { name: /user1/ }))
			.toHaveAttribute('href', '/profile/user1');
		await expect.element(page.getByText('Likes RPGs')).toBeInTheDocument();
		await expect.element(page.getByRole('button', { name: 'Load more' })).not.toBeInTheDocument();
	});

	it('shows an empty message that depends on the tab and the viewer', async () => {
		render(FollowListView, {
			username: 'alice',
			kind: 'following',
			users: [],
			followStats,
			isOwnProfile: true,
			loadPage: vi.fn()
		});

		await expect.element(page.getByText(/You aren.t following anyone yet/)).toBeInTheDocument();
	});

	it('loads more users page by page', async () => {
		const loadPage = vi.fn().mockResolvedValue(users(FOLLOWS_PAGE_SIZE + 1, 5));
		render(FollowListView, {
			username: 'alice',
			kind: 'followers',
			users: users(1, FOLLOWS_PAGE_SIZE),
			followStats,
			loadPage
		});

		await page.getByRole('button', { name: 'Load more' }).click();

		expect(loadPage).toHaveBeenCalledWith(2, FOLLOWS_PAGE_SIZE);
		await expect
			.element(page.getByRole('link', { name: new RegExp(`user${FOLLOWS_PAGE_SIZE + 5}`) }))
			.toBeInTheDocument();
		await expect.element(page.getByRole('button', { name: 'Load more' })).not.toBeInTheDocument();
	});

	it('shows an error when loading more users fails', async () => {
		const loadPage = vi.fn().mockRejectedValue(new ApiError(500, 'Server error'));
		render(FollowListView, {
			username: 'alice',
			kind: 'followers',
			users: users(1, FOLLOWS_PAGE_SIZE),
			followStats,
			loadPage
		});

		await page.getByRole('button', { name: 'Load more' }).click();

		await expect.element(page.getByRole('alert')).toHaveTextContent('Server error');
	});
});
