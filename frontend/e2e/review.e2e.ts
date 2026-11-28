import { expect, test } from '@playwright/test';
import { register, seededGame, uniqueUsername } from './helpers';

test.describe('Library entries and reviews', () => {
	test('a review marked as a spoiler is hidden from other users until revealed', async ({
		page,
		browser
	}) => {
		const username = uniqueUsername('e2e-review');
		const reviewText = `End-to-end review written by ${username}.`;
		await register(page, username);

		const game = await seededGame(page.request);
		await page.goto(`/games/${game.game_id}`);

		await page.locator('#log-status').selectOption('completed');
		await page.locator('#log-rating').selectOption('9');
		await page.locator('#log-review').fill(reviewText);
		await page.getByLabel('Review contains spoilers').check();
		await page.getByRole('button', { name: 'Save log' }).click();
		await expect(page.getByText('Saved to your library!')).toBeVisible();

		// game is now in user's library
		await page.goto('/me/library');
		await expect(page.getByRole('heading', { name: game.title }).first()).toBeVisible();

		// a guest sees the review hidden behind a spoiler warning
		const guest = await browser.newPage();
		await guest.goto(`${new URL(page.url()).origin}/games/${game.game_id}`);
		await guest.getByRole('button', { name: 'Most recent' }).click();

		const review = guest.locator('article').filter({ hasText: username });
		await expect(review).toBeVisible();
		await expect(review.getByText('Spoiler warning')).toBeVisible();

		await review.getByRole('button', { name: 'Reveal review' }).click();
		await expect(review.getByText('Spoiler warning')).toHaveCount(0);
		await expect(review.getByText(reviewText)).toBeVisible();
		await guest.close();
	});
});
