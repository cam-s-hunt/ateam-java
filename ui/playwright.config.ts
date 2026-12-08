import { defineConfig, devices } from '@playwright/test';

// Browser journeys against the production build served by bin/ateam (#352). Each test starts its own server
// from e2e/fixtures.ts, so there is no webServer here. Chromium only (#349 D6).
export default defineConfig({
	testDir: 'e2e',
	retries: 0,
	forbidOnly: !!process.env.CI,
	reporter: [['list']],
	use: {
		trace: 'retain-on-failure',
		screenshot: 'only-on-failure'
	},
	projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }]
});
