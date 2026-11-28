import { expect, test } from '@playwright/test';
import { E2E_PASSWORD, login, register, uniqueUsername } from './helpers';

test.describe('Accounts and sessions', () => {
	test('a new user registers, logs out and logs in again with the email address', async ({
		page
	}) => {
		const username = uniqueUsername('e2e-auth');
		await register(page, username);

		await page.getByRole('button', { name: 'Log out' }).click();
		await expect(page.getByRole('navigation').getByRole('link', { name: 'Log in' })).toBeVisible();
		await page.goto('/settings');
		await expect(page).toHaveURL(/\/login/);

		await login(page, `${username}@example.com`, E2E_PASSWORD);
		await page.goto('/settings');
		await expect(page).toHaveURL(/\/settings/);
	});

	test('a wrong password is rejected', async ({ page }) => {
		await page.goto('/login');
		await page.locator('#identifier').fill('demo');
		await page.locator('#password').fill('not-the-right-password');
		await page.getByRole('button', { name: 'Sign in' }).click();

		await expect(page.getByRole('alert')).toBeVisible();
		await expect(page).toHaveURL(/\/login/);
		await expect(page.getByRole('button', { name: 'Log out' })).toHaveCount(0);
	});

	test('a guest can see public profiles but not the settings', async ({ page }) => {
		await page.goto('/profile/demo');
		await expect(
			page.getByText('Demo account of the game library', { exact: false })
		).toBeVisible();

		await page.goto('/settings');
		await expect(page).toHaveURL(/\/login/);
	});
});
