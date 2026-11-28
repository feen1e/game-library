import { expect, test } from '@playwright/test';
import { SEED_PASSWORD, login } from './helpers';

test.describe('Library', () => {
	test.beforeEach(async ({ page }) => {
		await login(page, 'demo', SEED_PASSWORD);
	});

	test('a large library is loaded page by page', async ({ page }) => {
		await page.goto('/me/library');

		const summary = page.getByText(/Showing \d+ of \d+ games/);
		await expect(summary).toBeVisible();
		const [, firstShown, total] = (await summary.textContent())!.match(
			/Showing (\d+) of (\d+) games/
		)!;
		expect(Number(total)).toBeGreaterThan(Number(firstShown));

		await page.getByRole('button', { name: 'Load more' }).click();
		await expect(page.getByText(new RegExp(`Showing \\d+ of ${total} games`))).toBeVisible();
		const [, secondShown] = (await summary.textContent())!.match(/Showing (\d+) of/)!;
		expect(Number(secondShown)).toBeGreaterThan(Number(firstShown));
	});

	test('a status tab shows only the games with that status', async ({ page }) => {
		await page.goto('/me/library');

		const tab = page.getByRole('button', { name: /^Completed\s*\d+$/ });
		const count = (await tab.textContent())!.match(/(\d+)/)![1];
		await tab.click();

		await expect(page.getByText(new RegExp(`of ${count} games`))).toBeVisible();
	});
});
