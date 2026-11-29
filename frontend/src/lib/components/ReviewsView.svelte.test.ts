import { page } from 'vitest/browser';
import { describe, expect, it, vi } from 'vitest';
import { render } from 'vitest-browser-svelte';
import ReviewsView from './ReviewsView.svelte';
import { ApiError } from '#lib/api.ts';
import { REVIEWS_PAGE_SIZE, type UserReviewResult } from '#lib/types.ts';

function review(id: number): UserReviewResult {
	return {
		game_id: id,
		game_title: `Game ${id}`,
		cover_url: '',
		rating: 7,
		review: `Review of game ${id}`,
		contains_spoiler: false,
		updated_at: '2026-11-07T12:00:00Z'
	};
}

function reviews(from: number, count: number) {
	return Array.from({ length: count }, (_, i) => review(from + i));
}

describe('ReviewsView.svelte', () => {
	it('shows an empty state for another user', async () => {
		render(ReviewsView, { username: 'alice', initialReviews: [], loadPage: vi.fn() });

		await expect
			.element(page.getByRole('heading', { name: /alice.s reviews/ }))
			.toBeInTheDocument();
		await expect
			.element(page.getByText(/alice hasn.t written any reviews yet/))
			.toBeInTheDocument();
		await expect
			.element(page.getByRole('link', { name: 'Back to profile' }))
			.toHaveAttribute('href', '/profile/alice');
	});

	it('uses the owner wording on the user’s own profile', async () => {
		render(ReviewsView, {
			username: 'alice',
			initialReviews: [],
			isOwnProfile: true,
			loadPage: vi.fn(),
			profileHref: '/me'
		});

		await expect.element(page.getByRole('heading', { name: 'Your reviews' })).toBeInTheDocument();
		await expect
			.element(page.getByRole('link', { name: 'Back to profile' }))
			.toHaveAttribute('href', '/me');
	});

	it('does not offer more reviews when the first page is not full', async () => {
		render(ReviewsView, { username: 'alice', initialReviews: reviews(1, 3), loadPage: vi.fn() });

		await expect.element(page.getByText('Review of game 3')).toBeInTheDocument();
		await expect.element(page.getByRole('button', { name: 'Load more' })).not.toBeInTheDocument();
	});

	it('loads the next page and stops when it is the last one', async () => {
		const loadPage = vi.fn().mockResolvedValue(reviews(REVIEWS_PAGE_SIZE + 1, 2));
		render(ReviewsView, {
			username: 'alice',
			initialReviews: reviews(1, REVIEWS_PAGE_SIZE),
			loadPage
		});

		await page.getByRole('button', { name: 'Load more' }).click();

		expect(loadPage).toHaveBeenCalledWith(2, REVIEWS_PAGE_SIZE);
		await expect
			.element(page.getByText(`Review of game ${REVIEWS_PAGE_SIZE + 2}`))
			.toBeInTheDocument();
		await expect.element(page.getByText('Review of game 1', { exact: true })).toBeInTheDocument();
		await expect.element(page.getByRole('button', { name: 'Load more' })).not.toBeInTheDocument();
	});

	it('shows an error and keeps the button when loading fails', async () => {
		const loadPage = vi.fn().mockRejectedValue(new ApiError(503, 'Service unavailable'));
		render(ReviewsView, {
			username: 'alice',
			initialReviews: reviews(1, REVIEWS_PAGE_SIZE),
			loadPage
		});

		await page.getByRole('button', { name: 'Load more' }).click();

		await expect.element(page.getByRole('alert')).toHaveTextContent('Service unavailable');
		await expect.element(page.getByRole('button', { name: 'Load more' })).toBeEnabled();
	});
});
