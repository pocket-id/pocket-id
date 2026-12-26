import test, { expect, type Page } from '@playwright/test';
import { signupTokens, userGroups, users } from '../data';
import { setAppConfigValues } from '../utils/app-config.util';
import { cleanupBackend } from '../utils/cleanup.util';
import passkeyUtil from '../utils/passkey.util';
import { saveUnsavedChanges } from '../utils/unsaved-changes.util';

const signupModeOptions = {
	Disabled: 'Only admins',
	'Signup with token': 'People with a signup token',
	'Open Signup': 'Anyone'
};

async function setSignupMode(
	page: Page,
	mode: 'Disabled' | 'Signup with token' | 'Open Signup',
	signout = true
) {
	await page.goto('/settings/admin/application-configuration/signup');

	const option = page.getByRole('radio', { name: new RegExp(`^${signupModeOptions[mode]}`) });
	if (!(await option.isChecked())) {
		await option.click();
		await saveUnsavedChanges(page);
	}

	if (signout) {
		await page.context().clearCookies();
		await page.goto('/login');
	}
}

test.describe('Signup Token Creation', () => {
	test.beforeEach(async ({ page }) => {
		await cleanupBackend();
		await setSignupMode(page, 'Signup with token', false);
	});

	test('Create signup token', async ({ page }) => {
		await page.goto('/settings/admin/users');

		await page.getByRole('button', { name: 'Signup tokens' }).click();
		const sheet = page.getByRole('dialog', { name: 'Signup tokens' });
		await sheet.getByRole('button', { name: 'Create signup token' }).click();

		await page.getByLabel('Expires after').click();
		await page.getByRole('option', { name: '1 week' }).click();

		await page.getByLabel('Usage limit').fill('8');

		await page.getByLabel('Groups').click();
		await page.getByRole('option', { name: userGroups.developers.friendlyName }).click();
		await page.getByRole('option', { name: userGroups.designers.friendlyName }).click();
		await page.getByLabel('Groups').click();

		await page.getByRole('button', { name: 'Create signup token' }).click();
		await expect(page.getByRole('dialog', { name: 'Signup token created' })).toBeVisible();
		await expect(page.getByTestId('signup-token-link')).toContainText('/st/');
		await page.getByRole('button', { name: 'Done' }).click();

		// The groups are part of the details a row shows once expanded
		const row = page
			.getByRole('dialog', { name: 'Signup tokens' })
			.getByRole('button', { name: /0 of 8 used/ });
		await row.click();
		const details = page.locator(`#${await row.getAttribute('aria-controls')}`);
		await expect(details).toContainText(userGroups.developers.friendlyName);
		await expect(details).toContainText(userGroups.designers.friendlyName);
	});

	test('Send signup link by email', async ({ page }) => {
		// The link is sent in the background, so emails only have to be on for the form to offer it
		await setAppConfigValues(page.request, {
			smtpEnabled: 'true',
			smtpHost: 'smtp.example.com',
			smtpPort: '25',
			smtpFrom: 'noreply@example.com'
		});
		await page.goto('/settings/admin/users');

		await page.getByRole('button', { name: 'Signup tokens' }).click();
		const sheet = page.getByRole('dialog', { name: 'Signup tokens' });
		await sheet.getByRole('button', { name: 'Create signup token' }).click();
		await page.getByLabel('Email').fill('friend@example.com');
		await page.getByRole('button', { name: 'Send signup link' }).click();

		await expect(page.locator('[data-type="success"]')).toHaveText(
			'Signup link sent to friend@example.com'
		);
		const row = sheet.getByRole('button', { name: /friend@example\.com/ });
		await row.click();
		const details = page.locator(`#${await row.getAttribute('aria-controls')}`);
		await expect(details).toContainText('Sent to');
		await expect(details).toContainText('friend@example.com');
	});
});

test.describe('Initial User Signup', () => {
	test.beforeEach(async ({ page }) => {
		await page.context().clearCookies();
	});

	test('Initial Signup - success flow', async ({ page }) => {
		await cleanupBackend({ skipSeed: true });

		// A fresh install sends visitors of the landing page to the setup
		await page.goto('/');
		await page.waitForURL('/signup/setup');
		await page.getByLabel('First name').fill('Jane');
		await page.getByLabel('Last name').fill('Smith');
		await page.getByLabel('Username').fill('janesmith');
		await page.getByLabel('Email').fill('jane.smith@test.com');
		await page.getByRole('button', { name: 'Create admin account' }).click();

		// The new admin picks the optional features before adding a passkey
		await page.waitForURL('/signup/welcome');
		await expect(
			page.getByRole('heading', { name: 'Which features do you want to enable?' })
		).toBeVisible();
		await page.getByRole('switch', { name: 'APIs', exact: true }).click();
		await page.getByRole('button', { name: 'Continue' }).click();

		await page.waitForURL('/signup/add-passkey');
		await expect(page.getByRole('heading', { name: 'Add a passkey' })).toBeVisible();
		const features = await (await page.request.get('/api/features')).json();
		expect(features.apis.enabled).toBe(true);
		expect(features.apiKeys.enabled).toBe(false);
	});

	test('Initial Signup - concurrent requests create one administrator', async ({ request }) => {
		await cleanupBackend({ skipSeed: true });

		const requestCount = 20;
		const responses = await Promise.all(
			Array.from({ length: requestCount }, (_, index) =>
				request.post('/api/signup/setup', {
					data: {
						username: `race-admin-${index}`,
						email: `race-admin-${index}@example.invalid`,
						firstName: 'Race',
						lastName: `${index}`
					}
				})
			)
		);

		const successfulResponses = responses.filter((response) => response.status() === 200);
		const rejectedResponses = responses.filter((response) => response.status() === 409);

		expect(successfulResponses).toHaveLength(1);
		expect(rejectedResponses).toHaveLength(requestCount - 1);
		await expect(successfulResponses[0].json()).resolves.toMatchObject({ isAdmin: true });

		const usersResponse = await request.get('/api/admin/users');
		expect(usersResponse.status()).toBe(200);
		const users = await usersResponse.json();
		expect(users.data).toHaveLength(1);
		expect(users.data[0]).toMatchObject({ isAdmin: true });
	});

	test('Initial Signup - setup route unavailable after completion', async ({ page }) => {
		await cleanupBackend();
		await page.goto('/signup/setup');
		await expect(page.getByText('This page doesn’t exist.')).toBeVisible();
		await expect(page.getByRole('button', { name: 'Create admin account' })).not.toBeVisible();
	});
});

test.describe('User Signup', () => {
	test.beforeEach(async () => await cleanupBackend());

	test.describe('Signup Flows', () => {
		test('Signup is disabled - shows error message', async ({ page }) => {
			await setSignupMode(page, 'Disabled');

			await page.goto('/signup');

			await expect(page.getByRole('heading', { name: 'Sign-ups closed' })).toBeVisible();
		});

		test('Signup with token - success flow', async ({ page }) => {
			await setSignupMode(page, 'Signup with token');

			await page.goto(`/st/${signupTokens.valid.token}`);

			await page.getByLabel('First name').fill('John');
			await page.getByLabel('Last name').fill('Doe');
			await page.getByLabel('Username').fill('johndoe');
			await page.getByLabel('Email').fill('john.doe@test.com');

			await page.getByRole('button', { name: 'Create account' }).click();

			await page.waitForURL('/signup/add-passkey');
			await expect(page.getByRole('heading', { name: 'Add a passkey' })).toBeVisible();

			const response = await page.request.get('/api/users/me').then((res) => res.json());
			expect(response.userGroups.map((g) => g.id)).toContain(userGroups.developers.id);
		});

		test('Signup with token - invalid token shows error', async ({ page }) => {
			await setSignupMode(page, 'Signup with token');

			await page.goto('/st/invalid-token-123');
			await page.getByLabel('First name').fill('Complete');
			await page.getByLabel('Last name').fill('User');
			await page.getByLabel('Username').fill('completeuser');
			await page.getByLabel('Email').fill('complete.user@test.com');
			await page.getByRole('button', { name: 'Create account' }).click();

			await expect(page.getByText('Token is invalid or expired', { exact: true })).toBeVisible();
		});

		test('Signup with token - no token in URL shows error', async ({ page }) => {
			await setSignupMode(page, 'Signup with token');

			await page.goto('/signup');

			await expect(page.getByRole('heading', { name: 'Invite only' })).toBeVisible();
		});

		test('Open signup - success flow', async ({ page }) => {
			await setSignupMode(page, 'Open Signup');

			await page.goto('/signup');

			await expect(page.getByRole('heading', { name: 'Sign up' })).toBeVisible();

			await page.getByLabel('First name').fill('Jane');
			await page.getByLabel('Last name').fill('Smith');
			await page.getByLabel('Username').fill('janesmith');
			await page.getByLabel('Email').fill('jane.smith@test.com');

			// Hovering the link preloads the signed-out sign-in page, which must not show up once the account exists
			await page.getByRole('link', { name: 'Back' }).hover();
			await page.waitForTimeout(500);
			await page.getByRole('button', { name: 'Create account' }).click();

			await page.waitForURL('/signup/add-passkey');
			await expect(page.getByRole('heading', { name: 'Add a passkey' })).toBeVisible();
		});

		test('Open signup - validation errors', async ({ page }) => {
			await setSignupMode(page, 'Open Signup');

			await page.goto('/signup');

			await page.getByLabel('Email').fill('not-an-email');
			await page.getByRole('button', { name: 'Create account' }).click();

			await expect(page.getByText('Enter a valid email address')).toBeVisible();
		});

		test('Open signup - duplicate email shows error', async ({ page }) => {
			await setSignupMode(page, 'Open Signup');

			await page.goto('/signup');

			await page.getByLabel('First name').fill('Test');
			await page.getByLabel('Last name').fill('User');
			await page.getByLabel('Username').fill('testuser123');
			await page.getByLabel('Email').fill(users.tim.email);

			await page.getByRole('button', { name: 'Create account' }).click();

			await expect(page.getByText('Email is already in use', { exact: true })).toBeVisible();
		});

		test('Open signup - duplicate username shows error', async ({ page }) => {
			await setSignupMode(page, 'Open Signup');

			await page.goto('/signup');

			await page.getByLabel('First name').fill('Test');
			await page.getByLabel('Last name').fill('User');
			await page.getByLabel('Username').fill(users.tim.username);
			await page.getByLabel('Email').fill('newuser@test.com');

			await page.getByRole('button', { name: 'Create account' }).click();

			await expect(page.getByText('Username is already in use', { exact: true })).toBeVisible();
		});

		test('Complete signup flow with passkey creation', async ({ page }) => {
			await setSignupMode(page, 'Open Signup');

			await page.goto('/signup');
			await page.getByLabel('First name').fill('Complete');
			await page.getByLabel('Last name').fill('User');
			await page.getByLabel('Username').fill('completeuser');
			await page.getByLabel('Email').fill('complete.user@test.com');
			await page.getByRole('button', { name: 'Create account' }).click();

			await page.waitForURL('/signup/add-passkey');

			await (await passkeyUtil.init(page)).addPasskey('timNew');
			await page.getByRole('button', { name: 'Add passkey' }).click();

			await page.waitForURL('/settings/account');
			const backupReminder = page.getByRole('status').filter({ hasText: 'Add a backup passkey' });
			await expect(backupReminder).toBeVisible();

			// The dismissal is saved on the account, so it stays hidden after a reload until it expires
			await Promise.all([
				page.waitForResponse('**/api/users/me/preferences'),
				backupReminder.getByRole('button', { name: 'Dismiss' }).click()
			]);
			await expect(backupReminder).toBeHidden();
			await page.reload();
			await expect(page.getByRole('tab', { name: 'Profile' })).toBeVisible();
			await expect(backupReminder).toBeHidden();
		});

		test('Dismiss passkey setup during signup for one day', async ({ page }) => {
			await setSignupMode(page, 'Open Signup');

			await page.goto('/signup');
			await page.getByLabel('First name').fill('Skip');
			await page.getByLabel('Last name').fill('User');
			await page.getByLabel('Username').fill('skipuser');
			await page.getByLabel('Email').fill('skip.user@test.com');
			await page.getByRole('button', { name: 'Create account' }).click();

			await page.waitForURL('/signup/add-passkey');
			await expect(page.getByRole('heading', { name: 'Add a passkey' })).toBeVisible();

			// Cancelling the confirmation must keep passkey setup open
			await page.getByRole('button', { name: 'Skip for now' }).click();
			const dialog = page.getByRole('alertdialog', { name: 'Skip adding a passkey?' });
			await dialog.getByRole('button', { name: 'Cancel' }).click();
			await page.reload();
			await expect(page).toHaveURL('/signup/add-passkey');
			await expect(page.getByRole('heading', { name: 'Add a passkey' })).toBeVisible();

			// Confirming dismissal allows settings access without creating a passkey
			const dismissedAt = Date.now();
			await page.clock.setFixedTime(dismissedAt);
			await page.getByRole('button', { name: 'Skip for now' }).click();
			await dialog.getByRole('button', { name: 'Skip for now' }).click();

			await page.waitForURL('/settings/account');
			await expect(page.getByRole('status').getByText('Add a passkey')).toBeVisible();
			await page.getByRole('tab', { name: /^Passkeys/ }).click();
			const passkeysPanel = page.getByRole('tabpanel');
			await expect(passkeysPanel.getByRole('button', { name: 'Add passkey' })).toBeVisible();
			await expect(page.getByRole('list', { name: 'Passkeys' })).toHaveCount(0);
			await page.reload();
			await expect(page).toHaveURL('/settings/account#passkeys');
			await expect(passkeysPanel.getByRole('button', { name: 'Add passkey' })).toBeVisible();

			// Dismissal persists across settings pages until the one-day grace period expires
			await page.clock.setFixedTime(dismissedAt + 24 * 60 * 60 * 1000 - 1000);
			await page.goto('/settings/apps');
			await expect(page).toHaveURL('/settings/apps');
			await expect(page.getByRole('heading', { name: 'Add a passkey' })).not.toBeVisible();

			await page.clock.setFixedTime(dismissedAt + 24 * 60 * 60 * 1000);
			await page.reload();
			await expect(page).toHaveURL('/signup/add-passkey');
			await expect(page.getByRole('heading', { name: 'Add a passkey' })).toBeVisible();
		});

		test('Open signup with required email verification restricts the new account', async ({
			page
		}) => {
			// Required verification needs an SMTP server, but nothing listens on it, so the email sent at signup just fails
			await setAppConfigValues(page.request, {
				emailVerification: 'required',
				smtpEnabled: 'true',
				smtpHost: 'localhost',
				smtpFrom: 'pocket-id@test.com'
			});
			await setSignupMode(page, 'Open Signup');

			await page.goto('/signup');
			await page.getByLabel('First name').fill('Pending');
			await page.getByLabel('Last name').fill('User');
			await page.getByLabel('Username').fill('pendinguser');
			await page.getByLabel('Email').fill('pending.user@test.com');
			await page.getByRole('button', { name: 'Create account' }).click();

			await page.waitForURL('/signup/add-passkey');
			await page.getByRole('button', { name: 'Skip for now' }).click();
			await page
				.getByRole('alertdialog', { name: 'Skip adding a passkey?' })
				.getByRole('button', { name: 'Skip for now' })
				.click();

			await page.waitForURL('/settings/account');
			await expect(page.getByText('Verify your email address to use your account')).toBeVisible();
			await expect(page.getByText('your account will be deleted')).toBeVisible();

			await page.goto('/settings/apps');
			await expect(page).toHaveURL('/settings/account');
		});

		test('Signup is blocked in a browser without passkeys while nobody can get login codes by email', async ({
			page
		}) => {
			await setSignupMode(page, 'Open Signup');
			await page.addInitScript(() => Reflect.deleteProperty(window, 'PublicKeyCredential'));

			await page.goto('/signup');

			await expect(page.getByText('This browser doesn’t support passkeys')).toBeVisible();
			await expect(page.getByRole('button', { name: 'Create account' })).toBeHidden();
			await expect(page.getByRole('button', { name: 'Continue anyway' })).toBeHidden();
		});

		test('Token usage limit is enforced', async ({ page }) => {
			await setSignupMode(page, 'Signup with token');

			await page.goto(`/st/${signupTokens.fullyUsed.token}`);
			await page.getByLabel('First name').fill('Complete');
			await page.getByLabel('Last name').fill('User');
			await page.getByLabel('Username').fill('completeuser');
			await page.getByLabel('Email').fill('complete.user@test.com');
			await page.getByRole('button', { name: 'Create account' }).click();

			await expect(page.getByText('Token is invalid or expired', { exact: true })).toBeVisible();
		});
	});
});
