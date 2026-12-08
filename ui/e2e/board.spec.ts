import { test, expect } from './fixtures';

const columns = ['Needs Decision', 'Backlog', 'In Progress', 'In Review', 'Blocked / Hold', 'Done'];

// spec: openspec/specs/harness/spec.md#Requirement: Board state and authenticated API access
test('built board loads, renders every column and responds to a click once hydrated', async ({ page }) => {
	await page.goto('/');
	await expect(page.getByRole('heading', { name: 'Universal Agentic Harness & PM Board' })).toBeVisible();
	for (const name of columns) {
		await expect(page.getByRole('region', { name, exact: true })).toBeVisible();
	}
	// Server-rendered HTML alone would not react: only the hydrated app flips the pressed tab.
	const table = page.getByRole('button', { name: 'Table View' });
	await expect(table).toHaveAttribute('aria-pressed', 'false');
	await table.click();
	await expect(table).toHaveAttribute('aria-pressed', 'true');
	await expect(page.getByRole('region', { name: 'Backlog', exact: true })).toHaveCount(0);
});

// spec: openspec/specs/harness/spec.md#Requirement: Board state and authenticated API access
test('a created card moves between columns and the move survives a reload', async ({ page }) => {
	await page.goto('/');
	await page.getByRole('button', { name: '+ New Card' }).click();
	const dialog = page.getByRole('dialog', { name: 'New board card' });
	await dialog.getByLabel('Title').fill('E2E journey card');
	await dialog.getByRole('button', { name: 'Create Card' }).click();
	await expect(dialog).toBeHidden();

	const backlog = page.getByRole('region', { name: 'Backlog', exact: true });
	const card = backlog.getByRole('button', { name: /^Inspect card .+: E2E journey card$/ });
	await expect(card).toBeVisible();
	await card.click();
	await page.getByRole('combobox', { name: /^Move .+ to column$/ }).selectOption({ label: 'In Progress' });

	const inProgress = page.getByRole('region', { name: 'In Progress', exact: true });
	await expect(inProgress.getByRole('button', { name: /: E2E journey card$/ })).toBeVisible();
	await page.reload();
	await expect(inProgress.getByRole('button', { name: /: E2E journey card$/ })).toBeVisible();
	await expect(backlog.getByRole('button', { name: /: E2E journey card$/ })).toHaveCount(0);
});

// spec: openspec/specs/harness/spec.md#Requirement: Board state and authenticated API access
test('a failed state load shows the server error and Reload state recovers', async ({ page }) => {
	await page.route(
		'**/api/state',
		(route) => route.fulfill({ status: 500, json: { error: 'e2e: injected state failure' } }),
		{ times: 1 }
	);
	await page.goto('/');
	const alert = page.getByRole('alert').filter({ hasText: 'e2e: injected state failure' });
	await expect(alert).toBeVisible();
	await expect(page.getByRole('region', { name: 'Backlog', exact: true })).toHaveCount(0);

	await alert.getByRole('button', { name: 'Reload state' }).click();
	await expect(alert).toHaveCount(0);
	await expect(page.getByRole('region', { name: 'Backlog', exact: true })).toBeVisible();
});

// spec: openspec/specs/harness/spec.md#Requirement: Board state and authenticated API access
test('the new-card dialog works from the keyboard and returns focus to its opener', async ({ page }) => {
	await page.goto('/');
	const opener = page.getByRole('button', { name: '+ New Card' });
	await expect(page.getByRole('region', { name: 'Backlog', exact: true })).toBeVisible();
	await opener.focus();
	await page.keyboard.press('Enter');

	const dialog = page.getByRole('dialog', { name: 'New board card' });
	await expect(dialog).toBeVisible();
	await expect(dialog.getByLabel('Title')).toBeFocused();
	// A native modal dialog makes the page behind it inert: Tab cycles through the dialog's controls and, past the
	// last one, through the browser's own UI (activeElement is <body>), never onto the board behind it.
	const focusOutsideDialog = () =>
		dialog.evaluate((d) => document.activeElement !== document.body && !d.contains(document.activeElement));
	let returned = false;
	let leftPage = false;
	for (let i = 0; i < 20; i++) {
		await page.keyboard.press('Tab');
		expect(await focusOutsideDialog(), `focus reached the page behind the dialog after ${i + 1} Tab presses`).toBe(false);
		const inside = await dialog.evaluate((d) => d.contains(document.activeElement));
		if (!inside) leftPage = true;
		else if (leftPage) returned = true;
	}
	expect(returned, 'Tab cycled back into the dialog').toBe(true);

	await page.keyboard.press('Escape');
	await expect(dialog).toBeHidden();
	await expect(opener).toBeFocused();
});
