import { expect, type APIRequestContext, type Page } from '@playwright/test';
import { emailVerificationTokens, oidcClients, users } from '../data';
import { setAppConfigValues } from '../utils/app-config.util';
import authUtil from '../utils/auth.util';
import { cleanupBackend } from '../utils/cleanup.util';
import { lastEmailTo, test, verificationLinkPath, type SmtpSink } from '../utils/smtp.util';
import { saveUnsavedChanges } from '../utils/unsaved-changes.util';

// Requires email verification and points Pocket ID at the SMTP sink, so the verification links can be followed
async function requireEmailVerificationWithSmtp(request: APIRequestContext, smtp: SmtpSink) {
	await setAppConfigValues(request, { emailVerification: 'required', ...smtp.config });
}

// Builds the query of an authorization code request for the Nextcloud client
function nextcloudAuthorizeParams() {
	const oidcClient = oidcClients.nextcloud;
	return new URLSearchParams({
		client_id: oidcClient.id,
		response_type: 'code',
		scope: 'openid profile email',
		redirect_uri: oidcClient.callbackUrl,
		state: 'nXx-6Qr-owc1SHBa',
		nonce: 'P1gN3PtpKHJgKUVcLpLjm'
	});
}

// Creates an account on the sign-up page and skips adding a passkey, so the page ends up on the account settings
async function signUpWithoutPasskey(page: Page, username: string, email: string) {
	await page.goto('/signup');
	await page.getByLabel('Username').fill(username);
	await page.getByLabel('Email').fill(email);
	await page.getByRole('button', { name: 'Create account' }).click();

	await page.waitForURL('/signup/add-passkey');
	await page.getByRole('button', { name: 'Skip for now' }).click();
	await page
		.getByRole('alertdialog', { name: 'Skip adding a passkey?' })
		.getByRole('button', { name: 'Skip for now' })
		.click();
	await page.waitForURL('/settings/account');
}

// Marks Craig's email as verified through the admin API
async function markCraigVerified(request: APIRequestContext) {
	const craig = await request.get(`/api/admin/users/${users.craig.id}`).then((r) => r.json());
	const response = await request.put(`/api/admin/users/${users.craig.id}`, {
		data: { ...craig, emailVerified: true }
	});
	expect(response.ok()).toBe(true);
}

test.describe('Required email verification', () => {
	test.beforeEach(async ({ page, smtp }) => {
		await cleanupBackend();
		await requireEmailVerificationWithSmtp(page.request, smtp);

		// Craig is a regular user whose email is not verified yet
		await authUtil.changeUser(page, 'craig');
	});

	test('Unverified user can only reach their account', async ({ page }) => {
		await page.goto('/settings/apps');
		await page.waitForURL('/settings/account');

		await expect(page.getByText('Verify your email address to use your account')).toBeVisible();
		await expect(page.getByRole('link', { name: 'My Apps' })).toHaveCount(0);

		const response = await page.request.get('/api/users/me/clients');
		expect(response.status()).toBe(403);
	});

	test('Unverified user cannot sign in to a client', async ({ page }) => {
		await page.goto(`/authorize?${nextcloudAuthorizeParams().toString()}`);

		await expect(page).toHaveURL(/\/interaction\/error\?code=email_verification_required/);
		await expect(
			page.getByRole('paragraph').filter({
				hasText: 'You must verify your email address before you can sign in to applications'
			})
		).toBeVisible();

		await page.getByRole('link', { name: 'Verify email address' }).click();
		await page.waitForURL('/settings/account');
	});

	test('Unverified user is stopped right after signing in during authorization', async ({
		page
	}) => {
		// Sign out so the sign-in happens on the interaction page, with the passkey the setup already registered for Craig
		await page.context().clearCookies();
		await page.goto(`/authorize?${nextcloudAuthorizeParams().toString()}`);
		await page.getByRole('button', { name: 'Sign in with passkey' }).click();

		// Completing the sign-in step already requires a verified email, so the consent screen is never shown
		await expect(
			page.getByText('You must verify your email address before you can sign in to applications', {
				exact: true
			})
		).toBeVisible();
		await expect(page.getByTestId('scopes')).toHaveCount(0);

		await page.getByRole('link', { name: 'Verify email address' }).click();
		await page.waitForURL('/settings/account');
	});

	test('Verifying the email restores full access', async ({ page }) => {
		const token = emailVerificationTokens.find((t) => !t.expired)!.token;
		await page.goto(`/verify-email?token=${token}`);
		await page.waitForURL('/settings/account?emailVerificationState=success');

		await page.goto('/settings/apps');
		await expect(page).toHaveURL('/settings/apps');
		await expect(page.getByRole('link', { name: 'My apps', exact: true })).toBeVisible();
	});

	test('Unverified user can verify their email from their account', async ({ page, smtp }) => {
		await page.goto('/settings/account');
		await expect(page.getByText('Verify your email address to use your account')).toBeVisible();
		await expect(page.getByRole('tab', { name: 'Developers' })).toHaveCount(0);

		await page.getByRole('button', { name: 'Send email' }).click();
		await expect(page.getByText('Verification email sent successfully.')).toBeVisible();

		await page.goto(verificationLinkPath(smtp, users.craig.email));
		await page.waitForURL('/settings/account?emailVerificationState=success');
		await expect(page.getByText('Verify your email address to use your account')).toHaveCount(0);
		await expect(page.getByRole('tab', { name: 'Developers' })).toBeVisible();

		await page.goto('/settings/apps');
		await expect(page).toHaveURL('/settings/apps');
	});
});

test.describe('Email change with required verification', () => {
	test.beforeEach(async ({ page, smtp }) => {
		await cleanupBackend();
		await requireEmailVerificationWithSmtp(page.request, smtp);
		await markCraigVerified(page.request);
		await authUtil.changeUser(page, 'craig');
	});

	test('A new email takes effect once it is confirmed', async ({ page, smtp }) => {
		const newEmail = 'craig.new@test.com';
		await page.goto('/settings/account');
		await page.getByLabel('Email').fill(newEmail);
		await saveUnsavedChanges(page);

		// The verified email stays in effect and the account keeps full access until the change is confirmed
		await expect(page.getByText(`Waiting for you to confirm ${newEmail}`)).toBeVisible();
		await expect(page.getByLabel('Email')).toHaveValue(users.craig.email);
		await page.goto('/settings/apps');
		await expect(page).toHaveURL('/settings/apps');

		await page.goto(verificationLinkPath(smtp, newEmail));
		await page.waitForURL('/settings/account?emailVerificationState=success');

		await expect(page.getByLabel('Email')).toHaveValue(newEmail);
		await expect(page.getByText(`Waiting for you to confirm ${newEmail}`)).toHaveCount(0);
	});

	test('A canceled email change can no longer be confirmed', async ({ page, smtp }) => {
		const newEmail = 'craig.canceled@test.com';
		await page.goto('/settings/account');
		await page.getByLabel('Email').fill(newEmail);
		await saveUnsavedChanges(page);

		await page.getByRole('button', { name: 'Cancel change' }).click();
		await expect(page.getByText('Email change canceled.')).toBeVisible();
		await expect(page.getByText(`Waiting for you to confirm ${newEmail}`)).toHaveCount(0);

		await page.goto(verificationLinkPath(smtp, newEmail));
		await page.waitForURL(
			'/settings/account?emailVerificationState=Email+verification+token+is+invalid'
		);
		await expect(page.getByLabel('Email')).toHaveValue(users.craig.email);
	});
});

test('Signing up sends a verification link that unlocks the account', async ({ page, smtp }) => {
	await cleanupBackend();
	await requireEmailVerificationWithSmtp(page.request, smtp);
	await setAppConfigValues(page.request, { allowUserSignups: 'open' });
	await page.context().clearCookies();

	const email = 'verified.signup@test.com';
	await signUpWithoutPasskey(page, 'verifiedsignup', email);

	await page.goto(verificationLinkPath(smtp, email));
	await page.waitForURL('/settings/account?emailVerificationState=success');

	await page.goto('/settings/apps');
	await expect(page).toHaveURL('/settings/apps');
});

test.describe('Login codes for an email that was entered at sign-up', () => {
	const email = 'entered.signup@test.com';

	test.beforeEach(async ({ page, smtp }) => {
		await cleanupBackend();
		await setAppConfigValues(page.request, {
			...smtp.config,
			allowUserSignups: 'open',
			emailLoginCodes: 'enabled'
		});
		await page.context().clearCookies();
		await signUpWithoutPasskey(page, 'enteredsignup', email);
	});

	test('The user can turn them on by confirming the email while verification is disabled', async ({
		page,
		smtp
	}) => {
		await page.getByRole('tab', { name: 'Preferences' }).click();
		await page.getByRole('button', { name: 'Send email' }).click();
		await expect(page.locator('[data-type="success"]')).toHaveText(
			'Verification email sent successfully.'
		);

		await page.goto(verificationLinkPath(smtp, email));
		await page.waitForURL('/settings/account?emailVerificationState=success');
		await page.getByRole('tab', { name: 'Preferences' }).click();
		await expect(page.getByRole('switch', { name: 'Login codes by email' })).toBeChecked();
	});

	test('Someone whose browser has no passkeys signs up, confirms the email and signs in with a code', async ({
		page,
		smtp
	}) => {
		const email = 'no.passkeys@test.com';
		await page.context().clearCookies();
		await page.addInitScript(() => Reflect.deleteProperty(window, 'PublicKeyCredential'));

		// The codes go to the email, so it can't be left out here
		await page.goto('/signup');
		await page.getByRole('button', { name: 'Continue anyway' }).click();
		await page.getByLabel('Username').fill('nopasskeys');
		await page.getByRole('button', { name: 'Create account' }).click();
		await expect(page.getByRole('alert')).toHaveText('Required');
		await page.getByLabel('Email').fill(email);
		await page.getByRole('button', { name: 'Create account' }).click();

		await expect(page.getByRole('heading', { name: 'Confirm your email' })).toBeVisible();
		await page.getByRole('button', { name: 'Send email' }).click();
		await page.waitForURL('/settings/account');
		await page.goto(verificationLinkPath(smtp, email));
		await page.waitForURL('/settings/account?emailVerificationState=success');

		await page.context().clearCookies();
		await page.goto('/login/alternative/email');
		await page.getByLabel('Email').fill(email);
		await page.getByRole('button', { name: 'Email me a code' }).click();
		await page.waitForURL('/login/alternative/code');
		await expect.poll(() => lastEmailTo(smtp, email).body).toMatch(/\/lc\/\w+/);
		await page.goto(lastEmailTo(smtp, email).body.match(/\/lc\/\w+/)![0]);
		await page.getByRole('button', { name: 'Sign in', exact: true }).click();
		await page.waitForURL('/signup/add-passkey');
	});

	test('The owner of the mailbox gets no code but can free the email for their own account', async ({
		page,
		smtp
	}) => {
		await page.context().clearCookies();
		await page.goto('/login/alternative/email');
		await page.getByRole('textbox').fill(email);
		await page.locator('button[type="submit"]').click();
		await page.waitForURL('/login/alternative/code');

		// The email is sent in the background
		await expect.poll(() => smtp.emails.length).toBe(1);
		const releaseLink = lastEmailTo(smtp, email).body.match(/\/release-email\?token=[\w.-]+/)![0];
		expect(lastEmailTo(smtp, email).body).not.toContain('/lc/');

		await page.goto(releaseLink);
		await page.getByRole('button', { name: 'Remove email address' }).click();
		await expect(page.getByRole('heading', { name: 'Email address removed' })).toBeVisible();

		await page.goto(releaseLink);
		await page.getByRole('button', { name: 'Remove email address' }).click();
		await expect(page.getByRole('heading', { name: 'This link no longer works' })).toBeVisible();

		await signUpWithoutPasskey(page, 'mailboxowner', email);
	});
});
