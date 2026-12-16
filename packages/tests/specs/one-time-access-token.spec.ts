import test, { expect, type Browser, type Page } from '@playwright/test';
import { oneTimeAccessTokens } from '../data';
import { cleanupBackend } from '../utils/cleanup.util';
import { signedOutState } from '../utils/auth.util';
import { authFile } from '../utils/fs.util';
import passkeyUtil from '../utils/passkey.util';

test.beforeEach(async () => await cleanupBackend());

// Disable authentication for these tests
test.use({ storageState: signedOutState });

test('Sign in with login code', async ({ page }) => {
	const token = oneTimeAccessTokens.filter((t) => !t.expired)[0];
	await page.goto(`/lc/${token.token}`);
	await page.getByRole('button', { name: 'Sign in', exact: true }).click();

	await page.waitForURL('/settings/account');
	await expect(page.getByRole('heading', { name: 'Add a passkey' })).not.toBeVisible();
});

test('Sign in with login code without a passkey shows passkey setup', async ({ page }) => {
	await deletePasskeyAndSignInWithLoginCode(page);
	await page.waitForURL('/signup/add-passkey');
	await expect(page.getByRole('heading', { name: 'Add a passkey' })).toBeVisible();

	// Opening another settings page must still require passkey setup
	await page.goto('/settings/apps');
	await expect(page).toHaveURL('/signup/add-passkey');
	await expect(page.getByRole('heading', { name: 'Add a passkey' })).toBeVisible();
});

test('Skipping passkey setup needs no confirmation while the user gets login codes by email', async ({
	page,
	browser
}) => {
	await setEmailLoginEnabled(browser);
	await deletePasskeyAndSignInWithLoginCode(page);
	await page.waitForURL('/signup/add-passkey');

	await page.getByRole('button', { name: 'Skip for now' }).click();
	await page.waitForURL('/settings/account');
	await expect(page.getByRole('tab', { name: 'Passkeys' })).toBeVisible();
	await expect(page.getByRole('status').getByText('Add a passkey')).not.toBeVisible();
});

test('Login code from a link is not used until the user confirms', async ({ page, context }) => {
	const token = oneTimeAccessTokens.find((t) => !t.expired)!;

	// Simulate a mail scanner opening the link without interacting
	const scannerPage = await context.newPage();
	await scannerPage.goto(`/lc/${token.token}`);
	await expect(scannerPage.getByRole('button', { name: 'Sign in', exact: true })).toBeEnabled();
	await expect(
		scannerPage.getByText('Select Sign in to continue with your login code.')
	).toBeVisible();
	await expect(scannerPage).toHaveURL(/\/login\/alternative\/code/);
	await scannerPage.close();

	// The code must still be usable afterwards
	await page.goto(`/lc/${token.token}`);
	await page.getByRole('button', { name: 'Sign in', exact: true }).click();
	await page.waitForURL('/settings/account');
});

test('Sign in with expired login code fails', async ({ page }) => {
	const token = oneTimeAccessTokens.filter((t) => t.expired)[0];
	await page.goto(`/lc/${token.token}`);
	await page.getByRole('button', { name: 'Sign in', exact: true }).click();

	await expect(page.getByText('That code didn’t work. Check it and try again.')).toBeVisible();
});

test('Sign in with login code entered manually', async ({ page }) => {
	const token = oneTimeAccessTokens.find((t) => !t.expired)!;
	await page.goto('/lc');

	await page.getByLabel('Login code').fill(token.token);
	await page.getByRole('button', { name: 'Sign in', exact: true }).click();

	await page.waitForURL('/settings/account');
});

test('Sign in with login code entered manually fails', async ({ page }) => {
	const token = oneTimeAccessTokens.find((t) => t.expired)!;
	await page.goto('/lc');

	await page.getByLabel('Login code').fill(token.token);
	await page.getByRole('button', { name: 'Sign in', exact: true }).click();

	await expect(page.getByText('That code didn’t work. Check it and try again.')).toBeVisible();
});

test('Sign in with login code entered manually when email login is enabled', async ({
	browser,
	page
}) => {
	await setEmailLoginEnabled(browser);

	const token = oneTimeAccessTokens.find((t) => !t.expired)!;
	await page.goto('/lc');

	await page.getByLabel('Login code').fill(token.token);
	await page.getByRole('button', { name: 'Sign in', exact: true }).click();

	await page.waitForURL('/settings/account');
});

async function setEmailLoginEnabled(browser: Browser) {
	const context = await browser.newContext({
		baseURL: test.info().project.use.baseURL,
		storageState: authFile
	});
	const page = await context.newPage();

	try {
		const configResponse = await page.request.get('/api/admin/application-configuration');
		expect(configResponse.ok()).toBe(true);

		const config = Object.fromEntries(
			((await configResponse.json()) as Array<{ key: string; value: string }>).map(
				({ key, value }) => [key, value]
			)
		);
		config.emailLoginCodes = 'enabled';
		config.emailLoginCodesForAdmins = 'true';
		config.smtpEnabled = 'true';
		config.smtpHost = 'smtp.example.com';
		config.smtpFrom = 'id@example.com';

		const updateResponse = await page.request.put('/api/admin/application-configuration', {
			data: config
		});
		expect(updateResponse.ok()).toBe(true);
	} finally {
		await context.close();
	}
}

async function deletePasskeyAndSignInWithLoginCode(page: Page) {
	// Remove the existing passkey so the login code is the user's only way to sign in
	await page.goto('/login');
	await (await passkeyUtil.init(page)).addPasskey();
	await page.getByRole('button', { name: 'Sign in with passkey' }).click();
	await page.waitForURL('/settings/account');
	await page.getByRole('tab', { name: 'Passkeys' }).click();
	await page
		.getByRole('button', { name: /^Actions for / })
		.first()
		.click();
	await page.getByRole('menuitem', { name: 'Delete' }).click();
	await page.getByLabel('Delete Passkey').getByRole('button', { name: 'Delete' }).click();
	await expect(page.locator('[data-type="success"]')).toHaveText('Passkey deleted successfully');

	// Sign in through the real login-code flow
	await page.context().clearCookies();
	const token = oneTimeAccessTokens.find((t) => !t.expired)!;
	await page.goto(`/lc/${token.token}`);
	await page.getByRole('button', { name: 'Sign in', exact: true }).click();
}
