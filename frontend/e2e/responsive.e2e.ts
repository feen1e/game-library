import { expect, test } from '@playwright/test';

const viewports = [
	{ name: 'phone', width: 390, height: 844 },
	{ name: 'tablet', width: 820, height: 1180 },
	{ name: 'desktop', width: 1440, height: 900 }
];
const pages = ['/', '/games', '/login', '/register', '/profile/demo', '/profile/demo/library'];

for (const viewport of viewports) {
	test.describe(`Layout on a ${viewport.name} (${viewport.width}px)`, () => {
		test.use({ viewport: { width: viewport.width, height: viewport.height } });

		for (const path of pages) {
			test(`${path} has no horizontal scroll`, async ({ page }) => {
				await page.goto(path);
				await page.waitForLoadState('networkidle');
				const overflow = await page.evaluate(
					() => document.documentElement.scrollWidth - document.documentElement.clientWidth
				);
				expect(overflow).toBeLessThanOrEqual(0);
			});
		}
	});
}
