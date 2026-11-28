import { expect, type APIRequestContext, type Page } from '@playwright/test';

// password of the accounts seeded by `go run ./cmd/seed`
export const SEED_PASSWORD = 'dev-password-2026';
export const E2E_PASSWORD = 'e2e-password-123456';

export function uniqueUsername(prefix: string): string {
	return `${prefix}-${Date.now().toString(36)}${Math.floor(Math.random() * 1000)}`;
}

export async function register(
	page: Page,
	username: string,
	password = E2E_PASSWORD
): Promise<void> {
	await page.goto('/register', { waitUntil: 'networkidle' });
	await page.locator('#username').fill(username);
	await page.locator('#email').fill(`${username}@example.com`);
	await page.locator('#password').fill(password);
	await page.locator('#confirmPassword').fill(password);
	await page.getByRole('button', { name: 'Create account' }).click();
	await page.waitForURL('/');
	await expect(page.getByRole('button', { name: 'Log out' })).toBeVisible();
}

export async function login(page: Page, identifier: string, password: string): Promise<void> {
	await page.goto('/login', { waitUntil: 'networkidle' });
	await page.locator('#identifier').fill(identifier);
	await page.locator('#password').fill(password);
	await page.getByRole('button', { name: 'Sign in' }).click();
	await page.waitForURL('/');
	await expect(page.getByRole('button', { name: 'Log out' })).toBeVisible();
}

export interface PopularGame {
	game_id: number;
	title: string;
}

export async function seededGame(request: APIRequestContext): Promise<PopularGame> {
	const response = await request.get('/api/v1/games/popular');
	expect(response.ok()).toBeTruthy();
	const games = (await response.json()) as PopularGame[];
	expect(
		games.length,
		'the database must be seeded with `go run ./cmd/seed -reset`'
	).toBeGreaterThan(0);
	return games[0];
}
