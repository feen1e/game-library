import { defineConfig, devices } from '@playwright/test';

const baseURL = process.env.E2E_BASE_URL ?? 'http://localhost:5173';

export default defineConfig({
	testDir: 'e2e',
	testMatch: '**/*.e2e.{ts,js}',
	workers: 1,
	timeout: 60_000,
	reporter: [['list'], ['html', { open: 'never' }]],
	use: {
		baseURL,
		trace: 'retain-on-failure',
		screenshot: 'only-on-failure'
	},
	webServer: process.env.E2E_BASE_URL
		? undefined
		: {
				command: 'pnpm build && pnpm preview --port 5173 --strictPort',
				url: baseURL,
				reuseExistingServer: true,
				timeout: 120_000
			},
	projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }]
});
