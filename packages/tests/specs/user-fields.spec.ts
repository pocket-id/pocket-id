import test, { expect, type APIRequestContext, type Page } from '@playwright/test';
import { oidcClients, userGroups, users } from '../data';
import { setAppConfigValues } from '../utils/app-config.util';
import { cleanupBackend } from '../utils/cleanup.util';
import { saveUnsavedChanges } from '../utils/unsaved-changes.util';

const sshKey = 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIExample user@host';

async function setUserFields(page: Page, fields: object[]) {
	await setAppConfigValues(page.request, { userFields: JSON.stringify(fields) });
}

async function userinfoOf(request: APIRequestContext, userId: string) {
	const accessToken = await request
		.post('/api/test/accesstoken', { data: { client: oidcClients.nextcloud.id, user: userId } })
		.then((r) => r.text());
	return request
		.get('/api/oidc/userinfo', { headers: { Authorization: `Bearer ${accessToken}` } })
		.then((r) => r.json());
}

test.beforeEach(async () => await cleanupBackend());
// The reset also restores the application configuration, so the fields do not leak into other specs
test.afterEach(async () => await cleanupBackend());

test('Save an editable user field and expose it in userinfo', async ({ page }) => {
	await setUserFields(page, [
		{
			key: 'ssh_public_key',
			label: 'SSH public key',
			type: 'multiline',
			userAccess: 'editable',
			pattern: '^ssh-'
		}
	]);
	await page.goto('/settings/account');

	const input = page.getByLabel('SSH public key');
	await input.fill('not-a-key');
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByText('This does not match the required format')).toBeVisible();
	await expect(input).toHaveAttribute('aria-invalid', 'true');
	const account = await (await page.request.get('/api/users/me')).json();
	expect(account.customClaims.map((c: { key: string }) => c.key)).not.toContain('ssh_public_key');

	await input.fill(sshKey);
	await saveUnsavedChanges(page);

	const userinfo = await userinfoOf(page.request, users.tim.id);
	expect(userinfo.ssh_public_key).toBe(sshKey);
});

test('Hidden fields are not shown and readonly fields cannot be edited', async ({ page }) => {
	await setUserFields(page, [
		{ key: 'department', label: 'Department', userAccess: 'hidden' },
		{ key: 'display_name', userAccess: 'readonly' }
	]);
	await page.goto('/settings/account');

	await expect(page.getByLabel('Display Name')).toHaveAttribute('readonly', '');
	await expect(page.getByLabel('First name')).not.toHaveAttribute('readonly', '');
	await expect(page.getByLabel('Department')).toHaveCount(0);

	const response = await page.request.put('/api/users/me/custom-fields', {
		data: { department: 'Sales' }
	});
	expect(response.status()).toBe(400);
});

test('A group override makes a readonly field editable', async ({ page }) => {
	await setUserFields(page, [
		{
			key: 'department',
			label: 'Department',
			userAccess: 'readonly',
			groupAccess: [{ groupId: userGroups.developers.id, userAccess: 'editable' }]
		}
	]);
	await page.goto('/settings/account');

	const input = page.getByLabel('Department');
	await expect(input).toBeVisible();
	await expect(input).not.toHaveAttribute('readonly', '');
	await input.fill('Engineering');
	await saveUnsavedChanges(page);

	const userinfo = await userinfoOf(page.request, users.tim.id);
	expect(userinfo.department).toBe('Engineering');
});

test('Group claim values win over user values when preferred', async ({ page }) => {
	const userResponse = await page.request.put(`/api/admin/custom-claims/user/${users.tim.id}`, {
		data: [{ key: 'department', value: 'Sales' }]
	});
	expect(userResponse.ok()).toBe(true);
	const groupResponse = await page.request.put(
		`/api/admin/custom-claims/user-group/${userGroups.developers.id}`,
		{ data: [{ key: 'department', value: 'Engineering' }] }
	);
	expect(groupResponse.ok()).toBe(true);
	expect((await userinfoOf(page.request, users.tim.id)).department).toBe('Sales');

	await setAppConfigValues(page.request, { preferGroupCustomClaims: 'true' });
	expect((await userinfoOf(page.request, users.tim.id)).department).toBe('Engineering');
});

test('Open signup requires a required editable field', async ({ page }) => {
	await setUserFields(page, [
		{ key: 'discord_id', label: 'Discord ID', required: true, userAccess: 'editable' }
	]);
	await setAppConfigValues(page.request, { allowUserSignups: 'open' });
	await page.context().clearCookies();
	await page.goto('/signup');

	await page.getByLabel('First name').fill('Jane');
	await page.getByLabel('Last name').fill('Smith');
	await page.getByLabel('Username').fill('janesmith');
	await page.getByLabel('Email').fill('jane.smith@test.com');
	await page.getByRole('button', { name: 'Create account' }).click();
	await expect(page).toHaveURL(/\/signup$/);
	await expect(page.getByLabel('Discord ID')).toHaveAttribute('aria-invalid', 'true');

	await page.getByLabel('Discord ID').fill('jane#1234');
	await page.getByRole('button', { name: 'Create account' }).click();
	await page.waitForURL('/signup/add-passkey');
});
