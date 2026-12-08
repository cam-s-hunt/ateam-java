import { sveltekit } from '@sveltejs/kit/vite';
import { defineConfig } from 'vitest/config';

export default defineConfig({
	plugins: [sveltekit()],
	// Playwright owns e2e/.
	test: { include: ['src/**/*.test.ts'] }
});
