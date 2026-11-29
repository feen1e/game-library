import { page } from 'vitest/browser';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { render } from 'vitest-browser-svelte';
import PopularReviewCard from './PopularReviewCard.svelte';
import { api, ApiError } from '#lib/api.ts';
import type { PopularReviewResult } from '#lib/types.ts';

function review(overrides: Partial<PopularReviewResult> = {}): PopularReviewResult {
	return {
		user_id: 'user-1',
		username: 'alice',
		avatar_url: null,
		game_id: 220,
		game_title: 'Half-Life 2',
		cover_url: '',
		rating: 9,
		review: 'Still holds up today.',
		contains_spoiler: false,
		kudos_count: 4,
		has_kudos: false,
		updated_at: '2026-11-07T12:00:00Z',
		...overrides
	};
}

const kudosButton = () => page.getByRole('button', { name: /Kudos/ });

describe('PopularReviewCard.svelte', () => {
	afterEach(() => {
		vi.restoreAllMocks();
	});

	it('shows the author and the kudos count without a button for guests', async () => {
		render(PopularReviewCard, { review: review() });

		await expect
			.element(page.getByRole('link', { name: /alice/ }))
			.toHaveAttribute('href', '/profile/alice');
		await expect.element(page.getByText('4')).toBeInTheDocument();
		await expect.element(kudosButton()).not.toBeInTheDocument();
	});

	it('gives kudos optimistically and calls the API', async () => {
		const giveKudos = vi.spyOn(api.reviews, 'giveKudos').mockResolvedValue({ message: 'ok' });
		render(PopularReviewCard, { review: review(), canGiveKudos: true });

		await kudosButton().click();

		expect(giveKudos).toHaveBeenCalledWith(220, 'user-1');
		await expect.element(kudosButton()).toHaveAttribute('aria-pressed', 'true');
		await expect.element(kudosButton()).toHaveTextContent('5');
	});

	it('removes kudos the user has already given', async () => {
		const removeKudos = vi.spyOn(api.reviews, 'removeKudos').mockResolvedValue({ message: 'ok' });
		render(PopularReviewCard, {
			review: review({ has_kudos: true, kudos_count: 5 }),
			canGiveKudos: true
		});

		await kudosButton().click();

		expect(removeKudos).toHaveBeenCalledWith(220, 'user-1');
		await expect.element(kudosButton()).toHaveAttribute('aria-pressed', 'false');
		await expect.element(kudosButton()).toHaveTextContent('4');
	});

	it('rolls the kudos back when the API call fails', async () => {
		vi.spyOn(console, 'error').mockImplementation(() => {});
		vi.spyOn(api.reviews, 'giveKudos').mockRejectedValue(new ApiError(500, 'Server error'));
		render(PopularReviewCard, { review: review(), canGiveKudos: true });

		await kudosButton().click();

		await expect.element(kudosButton()).toHaveAttribute('aria-pressed', 'false');
		await expect.element(kudosButton()).toHaveTextContent('4');
		await expect.element(kudosButton()).toBeEnabled();
	});

	it('hides a spoiler review until the reader reveals it', async () => {
		render(PopularReviewCard, { review: review({ contains_spoiler: true }) });

		await page.getByRole('button', { name: 'Reveal review' }).click();
		await expect.element(page.getByText('Spoiler warning')).not.toBeInTheDocument();
	});
});
