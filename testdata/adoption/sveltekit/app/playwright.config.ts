import { defineConfig, devices } from '@playwright/test';

export default defineConfig({
	testDir: 'e2e',
	retries: 0,
	forbidOnly: !!process.env.CI,
	reporter: [['list']],
	use: { baseURL: 'http://127.0.0.1:4173', trace: 'retain-on-failure' },
	webServer: {
		// Build first, so the journey always runs the current source.
		command: 'npm run build && npm run preview -- --host 127.0.0.1 --port 4173 --strictPort',
		url: 'http://127.0.0.1:4173',
		reuseExistingServer: false,
		timeout: 120_000
	},
	projects: [{ name: 'chromium', use: { ...devices['Desktop Chrome'] } }]
});
