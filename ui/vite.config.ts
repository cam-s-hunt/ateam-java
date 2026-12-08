import { sveltekit } from '@sveltejs/kit/vite';
import { defineConfig } from 'vitest/config';

export default defineConfig({
	plugins: [sveltekit()],
	// Playwright owns e2e/; Vitest's default glob would also collect its *.spec.ts files (#352).
	test: { include: ['src/**/*.test.ts', 'scripts/**/*.test.js'] }
});
