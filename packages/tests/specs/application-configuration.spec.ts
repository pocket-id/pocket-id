import { expect, test } from '@playwright/test';
import { users } from '../data';
import { setAppConfigValues } from '../utils/app-config.util';
import { cleanupBackend } from '../utils/cleanup.util';
import { saveUnsavedChanges, unsavedChangesBar } from '../utils/unsaved-changes.util';

const configUrl = '/settings/admin/application-configuration';

test.beforeEach(async () => {
	await cleanupBackend();
});

test('Update general configuration', async ({ page }) => {
	await page.goto(configUrl);
	await page.waitForURL(`${configUrl}/general`);

	await page.getByLabel('Application name', { exact: true }).fill('Updated Name');

	await page.getByRole('combobox', { name: 'Home page' }).click();
	await page.getByRole('option', { name: 'My apps' }).click();
	await expect(unsavedChangesBar(page)).toContainText('2 unsaved changes');

	await saveUnsavedChanges(page);

	await page.reload();

	await expect(page.getByLabel('Application name', { exact: true })).toHaveValue('Updated Name');

	await page.getByRole('link', { name: 'Updated Name', exact: true }).click();
	await page.waitForURL('/settings/apps');
});

test('Disable automatic client secret creation', async ({ page }) => {
	await page.goto(`${configUrl}/oidc`);
	const autoCreateSecret = page.getByRole('switch', { name: 'Create a secret for new clients' });
	await expect(autoCreateSecret).toBeChecked();
	await autoCreateSecret.click();
	await saveUnsavedChanges(page);

	await page.reload();
	await expect(autoCreateSecret).not.toBeChecked();

	const response = await page.request.post('/api/admin/clients', {
		data: { name: 'No Automatic Secret' }
	});
	expect(response.status()).toBe(201);
	const createdClient = await response.json();
	expect(createdClient.createdSecret).toBeUndefined();
	expect(createdClient.credentials.secrets ?? []).toHaveLength(0);
});

test('Turning on a feature adds its tabs', async ({ page }) => {
	await page.goto(`/settings/admin/users/${users.craig.id}`);
	await expect(page.getByRole('tab', { name: 'General' })).toBeVisible();
	await expect(page.getByRole('tab', { name: /^Custom claims/ })).toHaveCount(0);

	await page.goto(`${configUrl}/features`);
	await page.getByRole('switch', { name: 'Custom claims' }).click();
	await expect(page.locator('[data-type="success"]')).toHaveText('Custom claims turned on');
	await expect(page.getByRole('switch', { name: 'Custom claims' })).toBeChecked();

	await page.goto(`/settings/admin/users/${users.craig.id}`);
	await expect(page.getByRole('tab', { name: /^Custom claims/ })).toBeVisible();
});

test('A feature in use cannot be turned off', async ({ page }) => {
	await page.goto(`${configUrl}/features`);

	const apis = page.getByRole('switch', { name: 'APIs' });
	await expect(apis).toBeChecked();
	await expect(apis).toBeDisabled();
	await expect(page.getByText('Stays on while any API exists.')).toBeVisible();
	await expect(page.getByRole('link', { name: 'APIs' })).toBeVisible();
});

test('Unsaved changes keep the current tab until they are saved or discarded', async ({ page }) => {
	await page.goto(`${configUrl}/general`);
	await page.getByLabel('Application name', { exact: true }).fill('Kept On Tab');

	await page.getByRole('tab', { name: 'Email' }).click();
	await expect(page.getByRole('tab', { name: 'General' })).toHaveAttribute('aria-selected', 'true');
	await expect(page).toHaveURL(`${configUrl}/general`);

	await saveUnsavedChanges(page);
	await page.getByRole('tab', { name: 'Email' }).click();
	await page.waitForURL(`${configUrl}/email`);
	await page.getByLabel('Host').fill('smtp.combined.test');
	await page.getByLabel('Port').fill('587');
	await page.getByLabel('From address').fill('combined@example.com');
	await saveUnsavedChanges(page);

	await page.getByRole('tab', { name: 'General' }).click();
	await expect(page.getByLabel('Application name', { exact: true })).toHaveValue('Kept On Tab');
	await page.getByRole('tab', { name: 'Email' }).click();
	await expect(page.getByLabel('Host')).toHaveValue('smtp.combined.test');
});

test('Invalid email configuration is not saved', async ({ page }) => {
	let updateRequests = 0;
	page.on('request', (request) => {
		if (
			request.method() === 'PATCH' &&
			new URL(request.url()).pathname === '/api/admin/application-configuration'
		) {
			updateRequests++;
		}
	});

	// Emails that are on need the whole server, so clearing the port must fail
	await setAppConfigValues(page.request, {
		smtpEnabled: 'true',
		smtpHost: 'smtp.example.com',
		smtpPort: '25',
		smtpFrom: 'id@example.com'
	});
	await page.goto(`${configUrl}/email`);
	await page.getByLabel('Host').fill('smtp.validation.test');
	await page.getByLabel('Port').fill('');
	await page.getByLabel('From address').fill('validation@example.com');

	await page.getByRole('button', { name: 'Save', exact: true }).click();

	const smtpPort = page.getByLabel('Port');
	await expect(
		unsavedChangesBar(page).getByText('Couldn’t save. Check the highlighted fields.')
	).toBeVisible();
	await expect(smtpPort).toHaveAttribute('aria-invalid', 'true');
	await expect(smtpPort).toBeFocused();
	expect(updateRequests).toBe(0);

	await smtpPort.fill('587');
	await expect(smtpPort).toHaveAttribute('aria-invalid', 'false');
	await saveUnsavedChanges(page);

	await page.reload();
	await expect(page.getByLabel('Host')).toHaveValue('smtp.validation.test');
	await expect(page.getByLabel('Port')).toHaveValue('587');
	await expect(page.getByLabel('From address')).toHaveValue('validation@example.com');
});

test.describe('Update sign-up configuration', () => {
	test.beforeEach(async ({ page }) => {
		await page.goto(`${configUrl}/signup`);
	});

	test('should save sign up mode', async ({ page }) => {
		await page.getByRole('radio', { name: /^Anyone/ }).click();

		await saveUnsavedChanges(page);

		await page.reload();

		await expect(page.getByRole('radio', { name: /^Anyone/ })).toBeChecked();
	});

	test('should save default user groups for new signups', async ({ page }) => {
		const developersOption = page.getByRole('option', { name: 'Developers' });
		const designersOption = page.getByRole('option', { name: 'Designers' });

		await page.getByRole('combobox', { name: 'Default groups' }).click();
		await developersOption.click();
		await expect(developersOption).toBeChecked();
		await designersOption.click();
		await expect(designersOption).toBeChecked();
		await page.keyboard.press('Escape');

		await saveUnsavedChanges(page);

		await page.reload();

		await page.getByRole('combobox', { name: 'Default groups' }).click();

		await expect(page.getByRole('option', { name: 'Developers' })).toBeChecked();
		await expect(page.getByRole('option', { name: 'Designers' })).toBeChecked();
	});

	test('should save default custom claims for new signups', async ({ page }) => {
		await setAppConfigValues(page.request, { enabledFeatures: '["customClaims"]' });
		await page.reload();
		await page.getByRole('button', { name: 'Add custom claim' }).click();
		await page.getByPlaceholder('Key').fill('test-claim');
		await page.getByPlaceholder('Value').fill('test-value');
		await page.getByRole('button', { name: 'Add another' }).click();
		await page.getByPlaceholder('Key').nth(1).fill('another-claim');
		await page.getByPlaceholder('Value').nth(1).fill('another-value');

		await saveUnsavedChanges(page);

		await page.reload();

		await expect(page.getByPlaceholder('Key').first()).toHaveValue('test-claim');
		await expect(page.getByPlaceholder('Value').first()).toHaveValue('test-value');
		await expect(page.getByPlaceholder('Key').nth(1)).toHaveValue('another-claim');
		await expect(page.getByPlaceholder('Value').nth(1)).toHaveValue('another-value');
	});
});

test('Update passkey configuration', async ({ page }) => {
	await page.goto(`${configUrl}/signin`);

	const userVerification = page.getByLabel('User verification');
	const authenticatorType = page.getByLabel('Allowed authenticator type');
	const allowSyncedPasskeys = page.getByRole('switch', { name: 'Allow synced passkeys' });
	const authenticatorVerification = page.getByLabel('Authenticator verification');

	await expect(userVerification).toContainText('Required');
	await userVerification.click();
	await page.getByRole('option', { name: /^Preferred/ }).click();

	await expect(authenticatorType).toContainText('Any passkey');
	await authenticatorType.click();
	await page.getByRole('option', { name: /^Security keys only/ }).click();

	await expect(allowSyncedPasskeys).toBeChecked();

	await expect(authenticatorVerification).toContainText('Not required');
	await authenticatorVerification.click();
	await page.getByRole('option', { name: /^FIDO Certified Level 2\+/ }).click();
	await expect(allowSyncedPasskeys).not.toBeChecked();
	await expect(allowSyncedPasskeys).toBeDisabled();

	await saveUnsavedChanges(page);

	const registrationResponse = await page.request.get('/api/webauthn/register/start');
	expect(registrationResponse.ok()).toBeTruthy();
	await expect(registrationResponse.json()).resolves.toMatchObject({
		authenticatorSelection: {
			authenticatorAttachment: 'cross-platform',
			userVerification: 'preferred'
		},
		attestation: 'direct'
	});

	const loginResponse = await page.request.get('/api/webauthn/login/start');
	expect(loginResponse.ok()).toBeTruthy();
	await expect(loginResponse.json()).resolves.toMatchObject({
		userVerification: 'preferred'
	});

	await page.reload();

	await expect(page.getByLabel('User verification')).toContainText('Preferred');
	await expect(page.getByLabel('Allowed authenticator type')).toContainText('Security keys only');
	await expect(page.getByRole('switch', { name: 'Allow synced passkeys' })).not.toBeChecked();
	await expect(page.getByLabel('Authenticator verification')).toContainText(
		'FIDO Certified Level 2+'
	);
});

test('Update email configuration', async ({ page }) => {
	await page.goto(`${configUrl}/email`);

	// Verification links go out by email, so verification waits until emails are enabled
	await expect(page.getByLabel('Email verification', { exact: true })).toBeDisabled();

	// Enabling asks for the server fields every email needs
	await page.getByRole('button', { name: 'Enable emails', exact: true }).click();
	await expect(page.getByLabel('Host')).toHaveAttribute('aria-invalid', 'true');

	await page.getByLabel('Host').fill('smtp.gmail.com');
	await page.getByLabel('Port').fill('587');
	await page.getByLabel('Username').fill('test@gmail.com');
	await page.getByLabel('Password').fill('password');
	await page.getByLabel('From address').fill('test@gmail.com');
	await page.getByRole('button', { name: 'Enable emails', exact: true }).click();
	await page.getByRole('alertdialog').getByRole('button', { name: 'Enable emails' }).click();
	await expect(page.getByRole('button', { name: 'Disable emails', exact: true })).toBeVisible();

	await page.getByLabel('Email verification', { exact: true }).click();
	await page.getByRole('option', { name: /^Required/ }).click();

	await saveUnsavedChanges(page);

	await page.reload();

	await expect(page.getByLabel('Host')).toHaveValue('smtp.gmail.com');
	await expect(page.getByLabel('Port')).toHaveValue('587');
	await expect(page.getByLabel('Username')).toHaveValue('test@gmail.com');
	// The saved password is never sent back to the browser
	await expect(page.getByLabel('Password')).toHaveValue('XXXXXXXXXX');
	await expect(page.getByLabel('From address')).toHaveValue('test@gmail.com');
	await expect(page.getByLabel('Email verification', { exact: true })).toContainText('Required');
});

test('Canceling enabling emails leaves no unsaved changes', async ({ page }) => {
	await setAppConfigValues(page.request, {
		smtpHost: 'smtp.example.com',
		smtpPort: '587',
		smtpFrom: 'id@example.com'
	});
	await page.goto(`${configUrl}/email`);

	await page.getByRole('button', { name: 'Enable emails', exact: true }).click();
	await page.getByRole('button', { name: 'Cancel' }).click();
	await expect(page.getByRole('alertdialog')).toBeHidden();
	await expect(unsavedChangesBar(page)).toBeHidden();
});

test('Login codes by email need emails', async ({ page }) => {
	await page.goto(`${configUrl}/signin`);
	const loginCodes = page.getByRole('combobox', { name: 'Login codes by email' });
	await expect(loginCodes).toBeDisabled();
	await expect(page.getByText('Enable emails on the Email tab first.')).toBeVisible();

	await setAppConfigValues(page.request, {
		smtpEnabled: 'true',
		smtpHost: 'smtp.example.com',
		smtpPort: '587',
		smtpFrom: 'id@example.com'
	});
	await page.reload();

	await loginCodes.click();
	await page.getByRole('option', { name: /^On / }).click();
	await page.getByLabel('Session duration', { exact: true }).fill('30');
	await saveUnsavedChanges(page);

	// Admins stay left out until they are included on purpose
	await page.reload();
	await expect(loginCodes).toHaveText('On');
	await expect(page.getByRole('switch', { name: 'Include admins' })).not.toBeChecked();
	await expect(page.getByLabel('Session duration', { exact: true })).toHaveValue('30');

	// The mail server can't be cleared while emails are on
	await page.goto(`${configUrl}/email`);
	await page.getByLabel('Host').fill('');
	await page.getByLabel('Port').fill('');
	await page.getByLabel('From address').fill('');
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByLabel('Host')).toHaveAttribute('aria-invalid', 'true');
	await page.reload();

	// Disabling emails also turns off the login codes, which can't work without them
	await page.getByRole('button', { name: 'Disable emails', exact: true }).click();
	await expect(page.getByText('Login codes by email are turned off too.')).toBeVisible();
	await page.getByRole('alertdialog').getByRole('button', { name: 'Disable emails' }).click();
	await expect(page.getByRole('button', { name: 'Enable emails', exact: true })).toBeVisible();

	await page.goto(`${configUrl}/signin`);
	await expect(loginCodes).toHaveText('Off');
	await expect(loginCodes).toBeDisabled();
});

test('Required email verification turns off treating new addresses as verified', async ({
	page
}) => {
	await setAppConfigValues(page.request, {
		smtpEnabled: 'true',
		smtpHost: 'smtp.example.com',
		smtpPort: '587',
		smtpFrom: 'id@example.com'
	});
	await page.goto(`${configUrl}/email`);

	const treatAsVerified = page.getByLabel('Treat new addresses as verified');
	await treatAsVerified.click();
	await expect(treatAsVerified).toBeChecked();

	await page.getByLabel('Email verification', { exact: true }).click();
	await page.getByRole('option', { name: /^Required/ }).click();

	await expect(treatAsVerified).not.toBeChecked();
	await expect(treatAsVerified).toBeDisabled();

	await page.getByLabel('Email verification', { exact: true }).click();
	await page.getByRole('option', { name: /^Optional/ }).click();

	await expect(treatAsVerified).toBeEnabled();
});

test('Save LDAP configuration while LDAP remains disabled', async ({ page }) => {
	test.skip(
		process.env.SKIP_LDAP_TESTS === 'true',
		'The form can only be saved with the settings of the LDAP server, which are not seeded'
	);

	await page.goto(`${configUrl}/ldap`);

	// isVisible does not wait, so wait for the status region that renders together with its action
	await expect(page.getByRole('region', { name: 'Status' })).toBeVisible();
	const disableButton = page.getByRole('button', { name: 'Disable LDAP', exact: true });
	if (await disableButton.isVisible()) {
		await disableButton.click();
		await page.getByRole('alertdialog').getByRole('button', { name: 'Disable LDAP' }).click();
		await expect(page.getByRole('button', { name: 'Enable LDAP', exact: true })).toBeVisible();
	}

	const softDeleteUsers = page.getByRole('switch', { name: 'Keep people removed from LDAP' });
	const originalValue = await softDeleteUsers.isChecked();
	await softDeleteUsers.click();
	await expect(unsavedChangesBar(page)).toContainText(/\d+ unsaved changes?/);

	await page.getByRole('button', { name: 'Discard', exact: true }).click();
	await expect(softDeleteUsers).toBeChecked({ checked: originalValue });

	await softDeleteUsers.click();
	await saveUnsavedChanges(page);

	await page.reload();
	await expect(page.getByRole('button', { name: 'Enable LDAP', exact: true })).toBeVisible();
	await expect(page.getByText('Not connected', { exact: true })).toBeVisible();
	await expect(page.getByRole('switch', { name: 'Keep people removed from LDAP' })).toBeChecked({
		checked: !originalValue
	});
});

test('should save the appearance for everyone', async ({ page }) => {
	await page.goto(`${configUrl}/appearance`);
	await page.getByRole('radio', { name: 'Classic', exact: true }).click();
	await saveUnsavedChanges(page);

	const config: { key: string; value: string }[] = await page.request
		.get('/api/application-configuration')
		.then((res) => res.json());
	const appearance = config.find(({ key }) => key === 'appearance')!;
	expect(JSON.parse(appearance.value).layout).toBe('classic');
});

test('should switch the sign-in layout to the login widget and back', async ({ page }) => {
	await page.goto(`${configUrl}/appearance`);
	const widget = page.getByRole('radio', { name: 'Login widget', exact: true });
	const panel = page.getByRole('radio', { name: 'Panel', exact: true });

	await widget.click();
	await expect(panel).not.toBeChecked();
	await saveUnsavedChanges(page);

	await page.goto('/logout');
	await expect(page.locator('[data-login-widget]')).toBeVisible();

	await page.goto(`${configUrl}/appearance`);
	await expect(widget).toBeChecked();
	await panel.click();
	await expect(widget).not.toBeChecked();
	await saveUnsavedChanges(page);

	await page.goto('/logout');
	await expect(page.getByRole('button', { name: 'Sign out' })).toBeVisible();
	await expect(page.locator('[data-login-widget]')).toHaveCount(0);
});

test('should test the sign-in screens with the unsaved appearance', async ({ page }) => {
	await page.goto(`${configUrl}/appearance`);
	await page.getByRole('radio', { name: 'Login widget', exact: true }).click();
	await page.getByRole('button', { name: 'Preview sign-in screens' }).click();

	// The unsaved layout applies, and the buttons lead through the steps without signing in
	const preview = page.getByRole('dialog', { name: 'Preview sign-in screens' });
	await expect(preview.locator('[data-login-widget]')).toBeVisible();
	await preview.getByRole('button', { name: 'Sign in with passkey' }).click();
	await expect(preview.getByRole('heading', { name: 'Stay signed in?' })).toBeVisible();
	await preview.getByRole('button', { name: 'Don’t stay signed in' }).click();
	await expect(preview.getByRole('heading', { name: 'Allow access' })).toBeVisible();
	await expect(preview.getByRole('checkbox', { name: /Groups/ })).toBeVisible();
	await preview.getByRole('button', { name: 'Continue to Grafana' }).click();
	await expect(preview.getByRole('heading', { name: 'Signed in' })).toBeVisible();
	await preview.getByRole('radio', { name: 'Sign-in failed' }).click();
	await expect(preview.getByRole('button', { name: 'Try again' })).toBeVisible();

	// The phone shows the step that is already open, in the phone layout of a frame that shares it with the bar
	await preview.getByRole('radio', { name: 'Phone', exact: true }).click();
	const phone = preview.frameLocator('iframe');
	await phone.getByRole('button', { name: 'Try again' }).click();
	await expect(phone.getByRole('heading', { name: 'Stay signed in?' })).toBeVisible();
	await expect(preview.getByRole('radio', { name: 'Stay signed in', exact: true })).toBeChecked();
	expect(await phone.locator('html').evaluate((html) => html.clientWidth)).toBe(390);

	// The browser keeps no choice from the preview, and leaving it keeps the draft unsaved
	expect(await page.evaluate(() => localStorage.getItem('keep-signed-in'))).toBe('true');
	await page.keyboard.press('Escape');
	await expect(preview).toBeHidden();
	await expect(unsavedChangesBar(page)).toBeVisible();
});

test.describe('Update application images', () => {
	test.beforeEach(async ({ page }) => {
		await page.goto(`${configUrl}/appearance`);
	});

	test('should detect image removals as unsaved changes', async ({ page }) => {
		await page
			.getByLabel('Replace sign-in background', { exact: true })
			.setInputFiles('resources/images/clouds.jpg');
		await saveUnsavedChanges(page);

		await page.getByRole('button', { name: 'Change sign-in background', exact: true }).click();
		await page.getByRole('menuitem', { name: 'Remove', exact: true }).click();
		await expect(page.getByText('Removed', { exact: true })).toBeVisible();
		await expect(unsavedChangesBar(page)).toContainText(/\d+ unsaved changes?/);

		await page.getByRole('button', { name: 'Discard', exact: true }).click();
		await expect(page.getByText('Removed', { exact: true })).toBeHidden();
	});

	test('should upload images and reset custom logos', async ({ page }) => {
		await page
			.getByLabel('Replace favicon', { exact: true })
			.setInputFiles('resources/images/w3-schools-favicon.ico');
		await page
			.getByLabel('Replace light logo', { exact: true })
			.setInputFiles('resources/images/pingvin-share-logo.png');
		await page
			.getByLabel('Replace dark logo', { exact: true })
			.setInputFiles('resources/images/cloud-logo.png');
		await page
			.getByLabel('Replace email logo', { exact: true })
			.setInputFiles('resources/images/pingvin-share-logo.png');
		await page
			.getByLabel('Replace default profile picture', { exact: true })
			.setInputFiles('resources/images/pingvin-share-logo.png');
		await page
			.getByLabel('Replace sign-in background', { exact: true })
			.setInputFiles('resources/images/clouds.jpg');
		await saveUnsavedChanges(page);

		await page.request
			.get('/api/application-assets/favicon')
			.then((res) => expect.soft(res.status()).toBe(200));
		await page.request
			.get('/api/application-assets/logo?light=true')
			.then((res) => expect.soft(res.status()).toBe(200));
		await page.request
			.get('/api/application-assets/logo?light=false')
			.then((res) => expect.soft(res.status()).toBe(200));
		await page.request
			.get('/api/application-assets/email')
			.then((res) => expect.soft(res.status()).toBe(200));
		await page.request
			.get('/api/application-assets/background')
			.then((res) => expect.soft(res.status()).toBe(200));

		for (const logo of ['light logo', 'dark logo']) {
			await page.getByRole('button', { name: `Change ${logo}`, exact: true }).click();
			await page.getByRole('menuitem', { name: 'Reset to default', exact: true }).click();
		}
		const logoDeleteResponses = [true, false].map((light) =>
			page.waitForResponse((response) => {
				const url = new URL(response.url());
				return (
					response.request().method() === 'DELETE' &&
					url.pathname === '/api/admin/application-assets/logo' &&
					url.searchParams.get('light') === String(light)
				);
			})
		);
		await saveUnsavedChanges(page);
		for (const response of await Promise.all(logoDeleteResponses)) {
			expect(response.status()).toBe(204);
		}

		// Without a custom logo the endpoint falls back to the logo bundled with Pocket ID
		await page.request
			.get('/api/application-assets/logo?light=true')
			.then((res) => expect.soft(res.status()).toBe(200));
		await page.request
			.get('/api/application-assets/logo?light=false')
			.then((res) => expect.soft(res.status()).toBe(200));

		// The bundled logo can be skipped to check whether a custom logo is set
		await page.request
			.get('/api/application-assets/logo?light=true&default=false')
			.then((res) => expect.soft(res.status()).toBe(404));
		await page.request
			.get('/api/application-assets/logo?light=false&default=false')
			.then((res) => expect.soft(res.status()).toBe(404));
	});

	test('should only allow png/jpeg for email logo', async ({ page }) => {
		const emailLogoInput = page.getByLabel('Replace email logo', { exact: true });

		await emailLogoInput.setInputFiles('resources/images/cloud-logo.svg');
		await page.getByRole('button', { name: 'Save', exact: true }).click();

		await expect(
			unsavedChangesBar(page).getByText('File must be of type PNG or JPEG', { exact: true })
		).toBeVisible();
	});
});
