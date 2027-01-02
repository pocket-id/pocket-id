import test, { expect } from '@playwright/test';
import { cleanupBackend } from '../utils/cleanup.util';
import { saveUnsavedChanges } from '../utils/unsaved-changes.util';

test.beforeEach(async () => await cleanupBackend());

test.describe('LDAP Integration', () => {
	test.skip(
		process.env.SKIP_LDAP_TESTS === 'true',
		'Skipping LDAP tests due to SKIP_LDAP_TESTS environment variable'
	);

	test('LDAP configuration is working properly', async ({ page }) => {
		await page.goto('/settings/admin/application-configuration/ldap');

		await expect(page.getByText('Connected', { exact: true })).toBeVisible();
		await expect(page.getByRole('button', { name: 'Disable LDAP', exact: true })).toBeVisible();
		await expect(page.getByLabel('Server URL')).toHaveValue(/ldap:\/\/.*/);
		await expect(page.getByLabel('Base DN')).not.toBeEmpty();

		await expect(page.getByLabel('User ID')).not.toBeEmpty();
		await expect(page.getByLabel('Username', { exact: true })).not.toBeEmpty();
		await expect(page.getByLabel('Email', { exact: true })).not.toBeEmpty();
		await expect(page.getByLabel('Group name')).not.toBeEmpty();

		const syncButton = page.getByRole('button', { name: 'Sync now' });
		await syncButton.click();
		await expect(page.locator('[data-type="success"]')).toHaveText('LDAP sync finished');
	});

	test('A group claim uses the synced LDAP attribute of its member', async ({ page }) => {
		const api = page.request;
		const config = '/api/admin/application-configuration';
		await page.goto('/settings/admin/application-configuration/ldap');
		const attributes = page.getByLabel('Attributes for custom claims');
		await attributes.fill('uid, givenName');
		await saveUnsavedChanges(page);
		await page.reload();
		await expect(attributes).toHaveValue('uid, givenName');
		await expect(await api.post(`${config}/sync-ldap`)).toBeOK();

		const users = await (await api.get('/api/admin/users')).json();
		const user = users.data.find((u: { username: string }) => u.username === 'testuser1');
		const groups = await (await api.get('/api/admin/user-groups')).json();
		const group = groups.data.find((g: { name: string }) => g.name === 'test_group');
		await expect(
			await api.put(`/api/admin/custom-claims/user-group/${group.id}`, {
				data: [{ key: 'mailbox', value: 'box-{{ldap.uid}}' }]
			})
		).toBeOK();

		const preview = async () => {
			const response = await api.post('/api/admin/claim-mapping-policies/preview', {
				data: {
					userId: user.id,
					scopes: ['openid', 'profile'],
					claimMappings: [
						{
							claimName: 'mailbox',
							sourceType: 'custom_claim',
							sourceValue: 'mailbox',
							scope: ['profile'],
							idToken: true
						}
					]
				}
			});
			await expect(response).toBeOK();
			return (await response.json()).idToken;
		};
		expect(await preview()).toEqual({ mailbox: 'box-testuser1' });

		// An unresolved user override still shadows the group template
		const userClaims = `/api/admin/custom-claims/user/${user.id}`;
		await expect(
			await api.put(userClaims, { data: [{ key: 'mailbox', value: '{{ldap.unavailable}}' }] })
		).toBeOK();
		expect(await preview()).not.toHaveProperty('mailbox');
		await expect(await api.put(userClaims, { data: [] })).toBeOK();
		expect(await preview()).toEqual({ mailbox: 'box-testuser1' });

		// Removing permission must take effect before the next sync
		await expect(await api.patch(config, { data: { ldapClaimAttributes: '[]' } })).toBeOK();
		expect(await preview()).not.toHaveProperty('mailbox');
	});

	test('LDAP users are synced into PocketID', async ({ page }) => {
		// Navigate to user management
		await page.goto('/settings/admin/users');

		// Verify the LDAP users exist
		await expect(page.getByText('testuser1@pocket-id.org')).toBeVisible();
		await expect(page.getByText('testuser2@pocket-id.org')).toBeVisible();

		// Check LDAP user details
		await page.getByRole('row', { name: 'testuser1' }).getByRole('button').click();
		await page.getByRole('menuitem', { name: 'Open' }).click();

		// Verify user source is LDAP
		await expect(page.getByText('LDAP').first()).toBeVisible();

		// Verify essential fields are filled
		await expect(page.getByLabel('Username')).not.toBeEmpty();
		await expect(page.getByLabel('Email')).not.toBeEmpty();
	});

	test('LDAP groups are synced into PocketID', async ({ page }) => {
		// Navigate to user groups
		await page.goto('/settings/admin/user-groups');

		// Verify LDAP groups exist
		await expect(page.getByRole('cell', { name: 'test_group' }).first()).toBeVisible();
		await expect(page.getByRole('cell', { name: 'admin_group' }).first()).toBeVisible();

		await page
			.getByRole('row', { name: 'test_group' })
			.getByRole('button', { name: /^Actions for / })
			.click();
		await page.getByRole('menuitem', { name: 'Open' }).click();

		// Verify group source is LDAP
		await expect(page.getByText('LDAP').first()).toBeVisible();
	});

	test('LDAP users cannot be modified in PocketID', async ({ page }) => {
		// Navigate to LDAP user details
		await page.goto('/settings/admin/users');
		await page.waitForLoadState('networkidle');

		await page.getByRole('row', { name: 'testuser1' }).getByRole('button').click();
		await page.getByRole('menuitem', { name: 'Open' }).click();

		// Verify key fields are disabled
		const usernameInput = page.getByLabel('Username');
		await expect(usernameInput).not.toBeEditable();
	});

	test('LDAP groups cannot be modified in PocketID', async ({ page }) => {
		// Navigate to LDAP group details
		await page.goto('/settings/admin/user-groups');
		await page.waitForLoadState('networkidle');

		await page
			.getByRole('row', { name: 'test_group' })
			.getByRole('button', { name: /^Actions for / })
			.click();
		await page.getByRole('menuitem', { name: 'Open' }).click();

		// Verify key fields are disabled
		const nameInput = page.getByLabel('Name', { exact: true });
		await expect(nameInput).not.toBeEditable();
	});
});
