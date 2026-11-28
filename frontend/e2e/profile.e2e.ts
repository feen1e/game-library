import { expect, test } from '@playwright/test';
import { register, uniqueUsername } from './helpers';

test.describe('Profile', () => {
	test('a changed bio is shown on the public profile', async ({ page, browser }) => {
		const username = uniqueUsername('e2e-bio');
		const bio = `Plays mostly roguelikes (${username}).`;
		await register(page, username);

		await page.goto('/settings');
		await page.locator('#settings-bio').fill(bio);
		await page.getByRole('button', { name: 'Save profile' }).click();
		await expect(page.getByRole('status')).toHaveText('Profile updated successfully');

		const guest = await browser.newPage();
		await guest.goto(`${new URL(page.url()).origin}/profile/${username}`);
		await expect(guest.getByText(bio)).toBeVisible();
		await guest.close();
	});
});
