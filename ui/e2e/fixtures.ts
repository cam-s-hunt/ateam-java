import { test as base } from '@playwright/test';
import { spawn, execFileSync, type ChildProcess } from 'node:child_process';
import { cpSync, mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const binary = process.env.ATEAM_E2E_BINARY || path.resolve(here, '../../bin/ateam');
const startTimeoutMs = 10_000;
const stopTimeoutMs = 5_000;

// A server environment with nothing inherited but PATH: a developer's GITEA_URL, GH_TOKEN or ATEAM_* would
// otherwise point the test server at a live forge or change its auth (#352 E1). HOME is the temp directory so
// git reads no user config.
function serverEnv(home: string): NodeJS.ProcessEnv {
	return {
		PATH: process.env.PATH ?? '',
		HOME: home,
		GIT_CONFIG_NOSYSTEM: '1',
		GIT_AUTHOR_NAME: 'e2e',
		GIT_AUTHOR_EMAIL: 'e2e@example.invalid',
		GIT_COMMITTER_NAME: 'e2e',
		GIT_COMMITTER_EMAIL: 'e2e@example.invalid'
	};
}

// startServer runs bin/ateam serve on a kernel-chosen loopback port and resolves with its URL once the server
// announces it; on timeout or early exit it kills the process and rejects with everything the server printed.
function startServer(cwd: string, env: NodeJS.ProcessEnv): Promise<{ url: string; proc: ChildProcess }> {
	return new Promise((resolve, reject) => {
		const proc = spawn(binary, ['serve', '--addr', '127.0.0.1:0'], { cwd, env, stdio: ['ignore', 'pipe', 'pipe'] });
		let output = '';
		const fail = (why: string) => {
			clearTimeout(timer);
			proc.kill('SIGKILL');
			reject(new Error(`ateam serve (${binary}) ${why}; output:\n${output}`));
		};
		const timer = setTimeout(() => fail(`did not announce a listen address within ${startTimeoutMs} ms`), startTimeoutMs);
		proc.on('error', (err) => fail(`failed to start: ${err.message}`));
		proc.on('exit', (code, signal) => fail(`exited before listening (code ${code}, signal ${signal})`));
		proc.stderr!.on('data', (d) => (output += d));
		proc.stdout!.on('data', (d) => {
			output += d;
			const m = /listening on (http:\/\/127\.0\.0\.1:\d+)/.exec(output);
			if (m) {
				clearTimeout(timer);
				proc.removeAllListeners('exit');
				resolve({ url: m[1], proc });
			}
		});
	});
}

async function stopServer(proc: ChildProcess): Promise<void> {
	if (proc.exitCode !== null || proc.signalCode !== null) return;
	const exited = new Promise<void>((resolve) => proc.once('exit', () => resolve()));
	proc.kill('SIGTERM');
	const timer = setTimeout(() => proc.kill('SIGKILL'), stopTimeoutMs);
	await exited;
	clearTimeout(timer);
}

// test is Playwright's test with baseURL pointed at a server of its own over a throwaway copy of e2e/repo, a
// git repository with no remote, so no test touches a user repository, a forge or another test's cards.
export const test = base.extend({
	baseURL: async ({}, use, testInfo) => {
		const dir = mkdtempSync(path.join(tmpdir(), 'ateam-e2e-'));
		try {
			cpSync(path.join(here, 'repo'), dir, { recursive: true });
			const env = serverEnv(dir);
			execFileSync('git', ['init', '-q', '-b', 'main'], { cwd: dir, env });
			execFileSync('git', ['add', '.'], { cwd: dir, env });
			execFileSync('git', ['commit', '-q', '-m', 'fixture'], { cwd: dir, env });
			const { url, proc } = await startServer(dir, env);
			let log = '';
			proc.stdout!.on('data', (d) => (log += d));
			proc.stderr!.on('data', (d) => (log += d));
			try {
				await use(url);
			} finally {
				await stopServer(proc);
				if (log) await testInfo.attach('ateam-serve.log', { body: log, contentType: 'text/plain' });
			}
		} finally {
			rmSync(dir, { recursive: true, force: true });
		}
	}
});

export { expect } from '@playwright/test';
