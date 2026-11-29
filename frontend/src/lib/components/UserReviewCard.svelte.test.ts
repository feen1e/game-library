import { page } from 'vitest/browser';
import { describe, expect, it } from 'vitest';
import { render } from 'vitest-browser-svelte';
import UserReviewCard from './UserReviewCard.svelte';
import type { UserReviewResult } from '#lib/types.ts';

function review(overrides: Partial<UserReviewResult> = {}): UserReviewResult {
	return {
		game_id: 220,
		game_title: 'Half-Life 2',
		cover_url: '',
		rating: 9,
		review: 'Still holds up today.',
		contains_spoiler: false,
		updated_at: '2026-11-07T12:00:00Z',
		...overrides
	};
}

describe('UserReviewCard.svelte', () => {
	it('shows the game, the rating and the review text', async () => {
		render(UserReviewCard, { review: review() });

		await expect
			.element(page.getByRole('link', { name: 'Half-Life 2' }).last())
			.toHaveAttribute('href', '/games/220');
		await expect.element(page.getByText('★ 9/10')).toBeInTheDocument();
		await expect.element(page.getByText('Still holds up today.')).toBeVisible();
		await expect.element(page.getByText('Spoiler warning')).not.toBeInTheDocument();
	});

	it('hides the rating badge for a review without a rating', async () => {
		render(UserReviewCard, { review: review({ rating: null }) });

		await expect.element(page.getByText(/\/10/)).not.toBeInTheDocument();
	});

	it('hides a spoiler review until the reader reveals it', async () => {
		render(UserReviewCard, { review: review({ contains_spoiler: true }) });

		await expect.element(page.getByText('Spoiler warning')).toBeInTheDocument();
		await page.getByRole('button', { name: 'Reveal review' }).click();

		await expect.element(page.getByText('Spoiler warning')).not.toBeInTheDocument();
		await expect.element(page.getByText('Still holds up today.')).toBeVisible();
	});
});
