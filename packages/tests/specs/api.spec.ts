import test, { expect } from '@playwright/test';
import * as jose from 'jose';
import { apis, oidcClients } from '../data';
import { setAppConfigValues } from '../utils/app-config.util';
import { cleanupBackend } from '../utils/cleanup.util';
import * as oidcUtil from '../utils/oidc.util';
import passkeyUtil from '../utils/passkey.util';
import { saveUnsavedChanges } from '../utils/unsaved-changes.util';

test.beforeEach(async () => await cleanupBackend());

function tokenScopes(claims: jose.JWTPayload): string[] {
	if (Array.isArray((claims as Record<string, unknown>).scp)) {
		return (claims as Record<string, unknown>).scp as string[];
	}
	if (typeof claims.scope === 'string') {
		return claims.scope.split(' ');
	}
	return [];
}

// The API that represents Pocket ID itself, which the backend seeds on every start
const pocketIdApi = { id: '00000000-0000-0000-0000-000000000000', name: 'Pocket ID' };

function tokenAudiences(claims: jose.JWTPayload): string[] {
	if (Array.isArray(claims.aud)) return claims.aud;
	if (typeof claims.aud === 'string') return [claims.aud];
	return [];
}

// ---------------------------------------------------------------------------
// Admin UI
// ---------------------------------------------------------------------------

test('Lists the preseeded API', async ({ page }) => {
	await page.goto('/settings/admin/apis');

	const row = page.getByRole('row', { name: apis.orders.name });
	await expect(row).toBeVisible();
	await expect(row).toContainText(apis.orders.resource);
});

test('Create API', async ({ page }) => {
	await page.goto('/settings/admin/apis');

	await page.getByRole('button', { name: 'Add API' }).click();
	await page.getByLabel('Name', { exact: true }).fill('Billing API');
	await page.getByLabel('Resource').fill('https://api.billing.test');
	await page.getByRole('dialog').getByRole('button', { name: 'Add API' }).click();

	await expect(page.locator('[data-type="success"]')).toHaveText('Billing API added');
	await page.waitForURL('/settings/admin/apis/*');

	await expect(page.getByLabel('Name', { exact: true })).toHaveValue('Billing API');
	await expect(page.getByLabel('Resource URI')).toHaveValue('https://api.billing.test');
});

test('Cannot create an API with the issuer as resource', async ({ page }) => {
	const { issuer } = await page.request
		.get('/.well-known/openid-configuration')
		.then((r) => r.json());

	await page.goto('/settings/admin/apis');
	await page.getByRole('button', { name: 'Add API' }).click();
	await page.getByLabel('Name', { exact: true }).fill('Reserved API');
	await page.getByLabel('Resource').fill(issuer);
	await page.getByRole('dialog').getByRole('button', { name: 'Add API' }).click();

	await expect(page.locator('[data-type="error"]')).toHaveText(
		'Resource is reserved by Pocket ID and cannot be used for a custom API'
	);
});

test('Edit the name of an API', async ({ page }) => {
	await page.goto(`/settings/admin/apis/${apis.orders.id}`);

	const name = page.getByRole('tabpanel', { name: 'General' }).getByLabel('Name', { exact: true });
	await name.fill('Orders API renamed');
	await saveUnsavedChanges(page);

	await page.reload();
	await expect(name).toHaveValue('Orders API renamed');
});

test('Change the resource URI of an API', async ({ page }) => {
	await page.goto(`/settings/admin/apis/${apis.orders.id}`);

	await page.getByLabel('Resource URI').fill('https://api.orders.test/v2/');
	await expect(page.getByText('Clients must switch to the new URI')).toHaveCSS('opacity', '1');
	await saveUnsavedChanges(page);

	// Pocket ID drops the trailing slash, so the saved URI no longer counts as a change
	await expect(page.getByText('Clients must switch to the new URI')).toHaveCSS('opacity', '0');
	const api = await (await page.request.get(`/api/admin/apis/${apis.orders.id}`)).json();
	expect(api.resource).toBe('https://api.orders.test/v2');
});

test('Change the signing algorithm of an API', async ({ page }) => {
	await page.goto(`/settings/admin/apis/${apis.orders.id}`);
	const advanced = page.getByRole('button', { name: /^Advanced/ });
	await advanced.click();

	const algorithm = page.getByRole('combobox', { name: 'Signing algorithm' });
	await expect(algorithm).toHaveText('Default (RS256)');
	await algorithm.click();
	await page.getByRole('option', { name: /^ML-DSA-65/ }).click();
	await expect(page.getByText('Only recent JWT libraries can verify ML-DSA tokens.')).toBeVisible();
	await saveUnsavedChanges(page);

	// A chosen algorithm keeps the Advanced section open
	await page.reload();
	await expect(algorithm).toHaveText('ML-DSA-65');
	let api = await (await page.request.get(`/api/admin/apis/${apis.orders.id}`)).json();
	expect(api.accessTokenSigningAlg).toBe('ML-DSA-65');

	await page.getByRole('button', { name: 'Reset Signing algorithm to default' }).click();
	await expect(algorithm).toHaveText('Default (RS256)');
	await saveUnsavedChanges(page);
	api = await (await page.request.get(`/api/admin/apis/${apis.orders.id}`)).json();
	expect(api.accessTokenSigningAlg).toBe('');

	// Pocket ID verifies the tokens of its own API itself, so admins can't change their algorithm
	await page.goto(`/settings/admin/apis/${pocketIdApi.id}`);
	await advanced.click();
	await expect(algorithm).toHaveText('HS256');
	await expect(algorithm).toBeDisabled();
});

test('Add a permission to an API', async ({ page }) => {
	await page.goto(`/settings/admin/apis/${apis.orders.id}`);
	await page.getByRole('tab', { name: 'Permissions' }).click();

	// The seeded API already has permissions, so the button reads "Add another"
	await page.getByRole('button', { name: 'Add another' }).click();
	await page.getByPlaceholder('Key', { exact: true }).last().fill('ship:orders');
	await page.getByPlaceholder('Name', { exact: true }).last().fill('Ship orders');
	await page.getByRole('button', { name: 'Icon: Key (default)' }).last().click();
	await page.getByPlaceholder('Search').fill('delivery');
	await page.getByRole('option', { name: 'delivery', exact: true }).click();
	await saveUnsavedChanges(page);

	await page.reload();
	await page.getByRole('tab', { name: 'Permissions' }).click();
	// The two seeded permissions plus the newly added one, which keeps its icon
	await expect(page.getByPlaceholder('Key', { exact: true })).toHaveCount(3);
	await expect(page.getByRole('button', { name: 'Icon: delivery' })).toBeVisible();
});

test('Delete an API', async ({ page }) => {
	await page.goto('/settings/admin/apis');

	await page.getByRole('row', { name: apis.orders.name }).getByRole('button').click();
	await page.getByRole('menuitem', { name: 'Delete' }).click();
	await page.getByRole('alertdialog').getByRole('button', { name: 'Delete' }).click();

	await expect(page.locator('[data-type="success"]')).toHaveText(`${apis.orders.name} deleted`);
	await expect(page.getByRole('row', { name: apis.orders.name })).not.toBeVisible();
});

test('Delete an API from the details page', async ({ page }) => {
	await page.goto(`/settings/admin/apis/${apis.orders.id}`);

	await page.getByRole('button', { name: 'More actions' }).click();
	await page.getByRole('menuitem', { name: 'Delete API' }).click();
	await page.getByRole('alertdialog').getByRole('button', { name: 'Delete' }).click();

	await expect(page.locator('[data-type="success"]')).toHaveText(`${apis.orders.name} deleted`);
	await page.waitForURL((url) => url.pathname === '/settings/admin/apis');
	await expect(page.getByRole('row', { name: apis.orders.name })).not.toBeVisible();
});

test('Grant a client user-delegated and client access to API permissions', async ({ page }) => {
	// Nextcloud has no API access granted by default
	await page.goto(`/settings/admin/clients/${oidcClients.nextcloud.id}`);

	// Open the Access tab, whose Advanced section lists no API yet, and add the Orders API
	await page.getByRole('tab', { name: 'Access', exact: true }).click();
	await page.getByRole('button', { name: /^Advanced/ }).click();
	await expect(
		page.getByText(`${oidcClients.nextcloud.name} can’t request tokens for any API.`)
	).toBeVisible();
	await page.getByRole('button', { name: 'Add API', exact: true }).first().click();
	await page.getByRole('row', { name: apis.orders.name }).click();

	// Grant read:orders and write:orders on behalf of users, but only write:orders for the client itself
	const dialog = page.getByRole('dialog');
	await dialog
		.getByRole('checkbox', {
			name: `On behalf of people: ${apis.orders.permissions.readOrders.name}`
		})
		.click();
	await dialog
		.getByRole('checkbox', {
			name: `On behalf of people: ${apis.orders.permissions.writeOrders.name}`
		})
		.click();
	await dialog
		.getByRole('checkbox', {
			name: `As itself: ${apis.orders.permissions.writeOrders.name}`
		})
		.click();
	await dialog.getByRole('button', { name: 'Save' }).click();

	await expect(page.locator('[data-type="success"]')).toHaveText('API access updated');
	// The dialogs carry rows with the same names, so the assertions below wait until they are gone
	await expect(page.getByRole('dialog')).toHaveCount(0);
	const row = page.getByRole('listitem').filter({ hasText: apis.orders.name });
	await expect(row).toContainText('On behalf of people: 2 of 2');
	await expect(row).toContainText('As itself: 1 of 2');

	// The API is not offered a second time, because the selection is filtered server-side
	await page.getByRole('button', { name: 'Add API', exact: true }).click();
	const picker = page.getByRole('dialog');
	await expect(picker.getByRole('row', { name: pocketIdApi.name })).toBeVisible();
	await expect(picker.getByRole('row', { name: apis.orders.name })).toHaveCount(0);
});

test('Grant a client access from the API details page', async ({ page }) => {
	await page.goto(`/settings/admin/apis/${apis.orders.id}`);

	// Nextcloud has no API access granted by default, so it can be picked from the client selection
	await page.getByRole('tab', { name: 'Clients' }).click();
	await page.getByRole('button', { name: 'Add client', exact: true }).click();
	await page.getByRole('dialog').getByRole('button', { name: oidcClients.nextcloud.name }).click();

	await page
		.getByRole('checkbox', {
			name: `On behalf of people: ${apis.orders.permissions.readOrders.name}`
		})
		.click();
	await page
		.getByRole('checkbox', {
			name: `As itself: ${apis.orders.permissions.writeOrders.name}`
		})
		.click();
	await page.getByRole('dialog').getByRole('button', { name: 'Save' }).click();

	await expect(page.locator('[data-type="success"]')).toHaveText('API access updated');
	await expect(page.getByRole('dialog')).toHaveCount(0);
	const row = page.getByRole('listitem').filter({ hasText: oidcClients.nextcloud.name });
	await expect(row).toContainText('On behalf of people: 1 of 2');

	// Clients that already have access are filtered out of the selection, the others stay
	await page.getByRole('button', { name: 'Add client', exact: true }).click();
	const picker = page.getByRole('dialog');
	await expect(picker.getByRole('button', { name: oidcClients.tailscale.name })).toBeVisible();
	await expect(picker.getByRole('button', { name: oidcClients.nextcloud.name })).toHaveCount(0);
	await expect(picker.getByRole('button', { name: oidcClients.immich.name })).toHaveCount(0);
	await page.keyboard.press('Escape');

	// The same grant shows up on the client's side of the relation
	// A granted API keeps the Access tab's Advanced section open
	await page.goto(`/settings/admin/clients/${oidcClients.nextcloud.id}`);
	await page.getByRole('tab', { name: 'Access', exact: true }).click();
	await expect(page.getByRole('listitem').filter({ hasText: apis.orders.name })).toContainText(
		'On behalf of people: 1 of 2'
	);
});

test('Grant a client access to an API without any permission', async ({ page, baseURL }) => {
	const client = oidcClients.nextcloud;
	const api = apis.orders;

	// The client is added with user-delegated access and no permission at all
	await page.goto(`/settings/admin/apis/${api.id}#clients`);
	await page.getByRole('button', { name: 'Add client', exact: true }).click();
	await page.getByRole('dialog').getByRole('button', { name: client.name }).click();
	await page.getByRole('dialog').getByRole('button', { name: 'Save access' }).click();

	await expect(page.locator('[data-type="success"]')).toHaveText('API access updated');
	await expect(page.getByRole('dialog')).toHaveCount(0);
	await expect(page.getByRole('listitem').filter({ hasText: client.name })).toContainText(
		'On behalf of people: 0 of 2'
	);

	// A resource request without any scope now succeeds, which is what MCP clients send
	const params = new URLSearchParams({
		client_id: client.id,
		response_type: 'code',
		resource: api.resource,
		redirect_uri: client.callbackUrl,
		state: 'nXx-6Qr-owc1SHBa'
	});

	const callbackUrl = await oidcUtil.interceptCallbackRedirect(
		page,
		new URL(client.callbackUrl).pathname,
		async () => {
			await page.goto(`/authorize?${params.toString()}`);
			await page.getByRole('button', { name: /^Continue to / }).click();
		}
	);
	const code = callbackUrl.searchParams.get('code');
	expect(code).toBeTruthy();

	const res = await oidcUtil.exchangeCode(page, {
		grant_type: 'authorization_code',
		redirect_uri: client.callbackUrl,
		code: code!,
		client_id: client.id,
		client_secret: client.secret
	});
	expect(res.access_token).toBeTruthy();

	// The token is audienced to the API and carries no scope
	const claims = jose.decodeJwt(res.access_token!);
	expect(tokenAudiences(claims)).toContain(api.resource);
	expect(tokenAudiences(claims)).not.toContain(baseURL);
	expect(tokenScopes(claims)).toEqual([]);
});

test('Revoke a client from the API details page', async ({ page }) => {
	// Immich is seeded with grants on the Orders API
	await page.goto(`/settings/admin/apis/${apis.orders.id}#clients`);

	const row = page.getByRole('listitem').filter({ hasText: oidcClients.immich.name });
	await expect(row).toBeVisible();
	await row.getByRole('button', { name: `Actions for ${oidcClients.immich.name}` }).click();
	await page.getByRole('menuitem', { name: 'Remove access' }).click();
	await page.getByRole('alertdialog').getByRole('button', { name: 'Remove access' }).click();

	await expect(page.locator('[data-type="success"]')).toHaveText('API access updated');
	await expect(row).not.toBeVisible();
});

test('Allow all metadata document clients for an API', async ({ page }) => {
	await setAppConfigValues(page.request, { enabledFeatures: '["cimd"]' });
	await page.goto(`/settings/admin/apis/${apis.orders.id}`);

	await page.getByRole('tab', { name: 'Metadata documents' }).click();
	await page.getByLabel('Allow all metadata document clients').click();
	await page.getByRole('checkbox', { name: apis.orders.permissions.readOrders.name }).click();
	await saveUnsavedChanges(page);

	await page.reload();
	await page.getByRole('tab', { name: 'Metadata documents' }).click();
	await expect(page.getByLabel('Allow all metadata document clients')).toBeChecked();
	await expect(
		page.getByRole('checkbox', { name: apis.orders.permissions.readOrders.name })
	).toBeChecked();
	await expect(
		page.getByRole('checkbox', { name: apis.orders.permissions.writeOrders.name })
	).not.toBeChecked();
});

// ---------------------------------------------------------------------------
// Authorization flow with the RFC 8707 resource parameter
// ---------------------------------------------------------------------------

test('Authorization with a resource parameter issues a token audienced to that API', async ({
	page,
	baseURL
}) => {
	const client = oidcClients.immich;
	const api = apis.orders;

	const params = new URLSearchParams({
		client_id: client.id,
		response_type: 'code',
		scope: 'openid email read:orders',
		resource: api.resource,
		redirect_uri: client.callbackUrl,
		state: 'nXx-6Qr-owc1SHBa',
		nonce: 'P1gN3PtpKHJgKUVcLpLjm'
	});

	const callbackUrl = await oidcUtil.interceptCallbackRedirect(
		page,
		new URL(client.callbackUrl).pathname,
		async () => {
			await page.goto(`/authorize?${params.toString()}`);
			await page.getByRole('button', { name: /^Continue to / }).click();
		}
	);
	const code = callbackUrl.searchParams.get('code');
	expect(code).toBeTruthy();

	const res = await oidcUtil.exchangeCode(page, {
		grant_type: 'authorization_code',
		redirect_uri: client.callbackUrl,
		code: code!,
		client_id: client.id,
		client_secret: client.secret
	});
	expect(res.access_token).toBeTruthy();

	const claims = jose.decodeJwt(res.access_token!);
	expect(tokenAudiences(claims)).toContain(api.resource);
	// Because openid was requested alongside the resource, the token also carries the issuer audience so it can still reach /userinfo
	expect(tokenAudiences(claims)).toContain(baseURL);
	expect(tokenScopes(claims)).toContain(api.permissions.readOrders.key);

	// The same token can be presented at userinfo, by the client's explicit opt-in of requesting openid
	const userinfo = await page.request.get('/api/oidc/userinfo', {
		headers: { Authorization: 'Bearer ' + res.access_token }
	});
	expect(userinfo.status()).toBe(200);
});

test('Consent screen shows the friendly permission name for a resource request', async ({
	page
}) => {
	const client = oidcClients.immich;
	const api = apis.orders;

	const params = new URLSearchParams({
		client_id: client.id,
		response_type: 'code',
		scope: 'openid read:orders',
		resource: api.resource,
		redirect_uri: client.callbackUrl,
		state: 'nXx-6Qr-owc1SHBa'
	});
	await page.goto(`/authorize?${params.toString()}`);

	const scopeList = page.getByTestId('scopes');
	await expect(scopeList).toBeVisible();
	// The permission's friendly name is shown, not the raw scope key
	await expect(scopeList.getByText(api.permissions.readOrders.name, { exact: true })).toBeVisible();

	// The icon the admin picked loads on demand from a file the build writes
	// The content type proves the file exists, because the backend answers unknown paths with the app shell
	const iconUrl = `/scope-icons/${api.permissions.readOrders.icon}.svg`;
	await expect(scopeList.locator(`span[style*="${iconUrl}"]`)).toBeVisible();
	const icon = await page.request.get(iconUrl);
	expect(icon.headers()['content-type']).toBe('image/svg+xml');
	expect(await icon.text()).toMatch(/^<svg /);
});

test('Requesting a custom scope without its resource is rejected with invalid_scope', async ({
	page
}) => {
	const client = oidcClients.immich;

	// The client is allowed read:orders, but it is requested without the resource parameter
	const params = new URLSearchParams({
		client_id: client.id,
		response_type: 'code',
		scope: 'openid read:orders',
		redirect_uri: client.callbackUrl,
		state: 'nXx-6Qr-owc1SHBa'
	});

	const callbackUrl = await oidcUtil.interceptCallbackRedirect(
		page,
		new URL(client.callbackUrl).pathname,
		async () => {
			await page.goto(`/authorize?${params.toString()}`);
		}
	);

	expect(callbackUrl.searchParams.get('error')).toBe('invalid_scope');
	expect(callbackUrl.searchParams.get('state')).toBe('nXx-6Qr-owc1SHBa');
});

// ---------------------------------------------------------------------------
// Separation of user-delegated and client (machine-to-machine) access
// ---------------------------------------------------------------------------

test('Client credentials issues a token for a client-granted permission', async ({ page }) => {
	const client = oidcClients.immich;
	const api = apis.orders;

	// write:orders is granted to Immich for client access
	const res = await oidcUtil.exchangeCode(page, {
		grant_type: 'client_credentials',
		client_id: client.id,
		client_secret: client.secret,
		scope: api.permissions.writeOrders.key,
		resource: api.resource
	});
	expect(res.access_token).toBeTruthy();

	const claims = jose.decodeJwt(res.access_token!);
	expect(tokenAudiences(claims)).toContain(api.resource);
	expect(tokenScopes(claims)).toContain(api.permissions.writeOrders.key);
});

test('Access tokens use the signing algorithm of their API', async ({ page }) => {
	const client = oidcClients.immich;
	const api = apis.orders;
	const jwks = () =>
		page.request.get('/.well-known/jwks.json').then((r) => r.json() as Promise<jose.JSONWebKeySet>);

	// The key of an API's algorithm is published as soon as the API uses it
	expect((await jwks()).keys.map((key) => key.alg)).toEqual(['RS256']);
	await page.request.patch(`/api/admin/apis/${api.id}`, {
		data: { accessTokenSigningAlg: 'ES384' }
	});
	expect((await jwks()).keys.map((key) => key.alg)).toEqual(['RS256', 'ES384']);

	const res = await oidcUtil.exchangeCode(page, {
		grant_type: 'client_credentials',
		client_id: client.id,
		client_secret: client.secret,
		scope: api.permissions.writeOrders.key,
		resource: api.resource
	});
	const { protectedHeader } = await jose.jwtVerify(
		res.access_token!,
		jose.createLocalJWKSet(await jwks()),
		{ audience: api.resource, algorithms: ['ES384'] }
	);
	expect(protectedHeader.alg).toBe('ES384');
});

test('Client credentials cannot mint a permission that is only user-delegated', async ({
	page
}) => {
	const client = oidcClients.immich;
	const api = apis.orders;

	// read:orders is only granted for user-delegated access
	const res = await oidcUtil.exchangeCode(page, {
		grant_type: 'client_credentials',
		client_id: client.id,
		client_secret: client.secret,
		scope: api.permissions.readOrders.key,
		resource: api.resource
	});

	expect(res.access_token).toBeFalsy();
	expect(res.error).toBe('invalid_scope');
});

test('Authorization on behalf of a user cannot request a client-only permission', async ({
	page
}) => {
	const client = oidcClients.immich;
	const api = apis.orders;

	// write:orders is only granted for client access, so users cannot be asked to delegate it
	const params = new URLSearchParams({
		client_id: client.id,
		response_type: 'code',
		scope: `openid ${api.permissions.writeOrders.key}`,
		resource: api.resource,
		redirect_uri: client.callbackUrl,
		state: 'nXx-6Qr-owc1SHBa'
	});

	const callbackUrl = await oidcUtil.interceptCallbackRedirect(
		page,
		new URL(client.callbackUrl).pathname,
		async () => {
			await page.goto(`/authorize?${params.toString()}`);
		}
	);

	// The authorize endpoint collapses every resource-targeted scope/resource failure into a generic invalid_request
	expect(callbackUrl.searchParams.get('error')).toBe('invalid_request');
	expect(callbackUrl.searchParams.get('state')).toBe('nXx-6Qr-owc1SHBa');
});

// ---------------------------------------------------------------------------
// Token exchange
// ---------------------------------------------------------------------------

test('The client of an API exchanges the tokens it receives for tokens of another API', async ({
	page
}) => {
	const app = oidcClients.immich;
	const server = oidcClients.nextcloud;

	// The server behind the Orders API may access the Billing API for people
	const billing = await (
		await page.request.post('/api/admin/apis', {
			data: { name: 'Billing API', resource: 'https://api.billing.test' }
		})
	).json();
	await page.request.put(`/api/admin/apis/${billing.id}/clients/${server.id}`, {
		data: {
			userDelegatedAccess: true,
			clientAccess: false,
			userDelegatedPermissionIds: [],
			clientPermissionIds: []
		}
	});

	// A person signs in to the app, which gets a token for the Orders API
	const params = new URLSearchParams({
		client_id: app.id,
		response_type: 'code',
		scope: `openid profile ${apis.orders.permissions.readOrders.key}`,
		resource: apis.orders.resource,
		redirect_uri: app.callbackUrl,
		state: 'nXx-6Qr-owc1SHBa'
	});
	const callbackUrl = await oidcUtil.interceptCallbackRedirect(
		page,
		new URL(app.callbackUrl).pathname,
		async () => {
			await page.goto(`/authorize?${params.toString()}`);
			await page.getByRole('button', { name: /^Continue to / }).click();
		}
	);
	const { access_token: subjectToken } = await oidcUtil.exchangeCode(page, {
		grant_type: 'authorization_code',
		redirect_uri: app.callbackUrl,
		code: callbackUrl.searchParams.get('code')!,
		client_id: app.id,
		client_secret: app.secret
	});
	const exchange = () =>
		oidcUtil.exchangeCode(page, {
			grant_type: 'urn:ietf:params:oauth:grant-type:token-exchange',
			subject_token: subjectToken!,
			subject_token_type: 'urn:ietf:params:oauth:token-type:access_token',
			resource: billing.resource,
			client_id: server.id,
			client_secret: server.secret
		});

	// The server can only exchange the token once it is the client of the Orders API
	expect((await exchange()).error).toBe('invalid_request');
	await page.goto(`/settings/admin/apis/${apis.orders.id}`);
	await page.getByRole('button', { name: /^Advanced/ }).click();
	const client = page.getByRole('combobox', { name: 'Token exchange' });
	await client.click();
	await page.getByPlaceholder('Search').fill(server.name);
	await page.getByRole('option', { name: server.name }).click();
	await saveUnsavedChanges(page);
	await page.reload();
	await expect(client).toHaveText(server.name);

	const res = await exchange();
	const claims = jose.decodeJwt(res.access_token!);
	expect(tokenAudiences(claims)).toContain(billing.resource);
	expect(tokenScopes(claims)).toEqual(['openid', 'profile']);
	expect(claims.client_id).toBe(server.id);

	const userInfo = await page.request.get('/api/oidc/userinfo', {
		headers: { Authorization: `Bearer ${res.access_token}` }
	});
	expect((await userInfo.json()).preferred_username).toBe('tim');

	await page.getByRole('button', { name: 'Reset Token exchange to default' }).click();
	await saveUnsavedChanges(page);
	expect((await exchange()).error).toBe('invalid_request');
});

// ---------------------------------------------------------------------------
// Pocket ID's own API as a resource
// ---------------------------------------------------------------------------

test('A client calls Pocket ID with an access token for the built-in API', async ({
	page,
	baseURL,
	playwright
}) => {
	const client = oidcClients.immich;
	const resource = `${baseURL}/api`;

	// Admins grant clients access to the built-in API like to any other API
	await page.goto(`/settings/admin/apis/${pocketIdApi.id}`);
	await expect(page.getByText('Built-in', { exact: true })).toBeVisible();
	await page.getByRole('tab', { name: 'Clients' }).click();
	await page.getByRole('button', { name: 'Add client', exact: true }).click();
	await page.getByRole('dialog').getByRole('button', { name: client.name }).click();
	await page.getByRole('checkbox', { name: 'On behalf of people: Users · Read' }).click();
	await page.getByRole('dialog').getByRole('button', { name: 'Save' }).click();
	await expect(page.locator('[data-type="success"]')).toHaveText('API access updated');

	const params = new URLSearchParams({
		client_id: client.id,
		response_type: 'code',
		scope: 'users:read',
		resource,
		redirect_uri: client.callbackUrl,
		state: 'nXx-6Qr-owc1SHBa'
	});
	const callbackUrl = await oidcUtil.interceptCallbackRedirect(
		page,
		new URL(client.callbackUrl).pathname,
		async () => {
			await page.goto(`/authorize?${params.toString()}`);
			await expect(page.getByText('Users · Read')).toBeVisible();
			await page.getByRole('button', { name: /^Continue to / }).click();
		}
	);
	const res = await oidcUtil.exchangeCode(page, {
		grant_type: 'authorization_code',
		redirect_uri: client.callbackUrl,
		code: callbackUrl.searchParams.get('code')!,
		client_id: client.id,
		client_secret: client.secret
	});
	expect(tokenAudiences(jose.decodeJwt(res.access_token!))).toEqual([resource]);

	// The context would inherit the signed-in session cookie, so it is cleared to let only the access token authenticate the requests
	const apiClient = await playwright.request.newContext({
		baseURL,
		storageState: { cookies: [], origins: [] },
		extraHTTPHeaders: { Authorization: `Bearer ${res.access_token}` }
	});
	expect((await apiClient.get('/api/admin/users')).status()).toBe(200);
	expect(
		(await apiClient.post('/api/admin/users', { data: { username: 'not-allowed' } })).status()
	).toBe(403);
	await apiClient.dispose();
});

test('A client calls Pocket ID as itself with the client credentials grant', async ({
	page,
	baseURL,
	playwright
}) => {
	const client = oidcClients.tailscale;

	// A client acting as itself can only get admin scopes, and the ones amounting to admin access come with a warning
	await page.goto(`/settings/admin/apis/${pocketIdApi.id}`);
	await page.getByRole('tab', { name: 'Clients' }).click();
	await page.getByRole('button', { name: 'Add client', exact: true }).click();
	await page.getByRole('dialog').getByRole('button', { name: client.name }).click();
	const dialog = page.getByRole('dialog');
	await expect(dialog.getByRole('checkbox', { name: 'As itself: Profile · Read' })).toBeDisabled();
	await dialog.getByRole('checkbox', { name: 'As itself: Admin access' }).click();
	await expect(dialog.getByText('This client can act as an admin')).toBeVisible();
	await dialog.getByRole('checkbox', { name: 'As itself: Admin access' }).click();
	await expect(dialog.getByText('This client can act as an admin')).toHaveCount(0);
	await dialog.getByRole('checkbox', { name: 'As itself: Users · Read' }).click();
	await dialog.getByRole('button', { name: 'Save' }).click();
	await expect(page.locator('[data-type="success"]')).toHaveText('API access updated');

	const res = await oidcUtil.exchangeCode(page, {
		grant_type: 'client_credentials',
		client_id: client.id,
		client_secret: client.secret,
		resource: `${baseURL}/api`
	});
	expect(tokenScopes(jose.decodeJwt(res.access_token!))).toEqual(['users:read']);
	// Only Pocket ID verifies the tokens of its own API, so they are signed with an internal key that is never published
	expect(jose.decodeProtectedHeader(res.access_token!).alg).toBe('HS256');

	// The context would inherit the signed-in session cookie, so it is cleared to let only the access token authenticate the requests
	const apiClient = await playwright.request.newContext({
		baseURL,
		storageState: { cookies: [], origins: [] },
		extraHTTPHeaders: { Authorization: `Bearer ${res.access_token}` }
	});
	expect((await apiClient.get('/api/admin/users')).status()).toBe(200);
	// The client has no account of its own
	const me = await apiClient.get('/api/users/me');
	expect(me.status()).toBe(403);
	expect((await me.json()).code).toBe('client_token_auth_not_allowed');
	await apiClient.dispose();
});

test('Consent screen warns before an app gets scopes that amount to admin access', async ({
	page,
	baseURL
}) => {
	const client = oidcClients.immich;
	const api = await (await page.request.get(`/api/admin/apis/${pocketIdApi.id}`)).json();
	const permissionIds = api.permissions
		.filter((p: { key: string }) => ['users:read', 'admin-access:write'].includes(p.key))
		.map((p: { id: string }) => p.id);
	await page.request.put(`/api/admin/apis/${pocketIdApi.id}/clients/${client.id}`, {
		data: {
			userDelegatedAccess: true,
			clientAccess: false,
			userDelegatedPermissionIds: permissionIds,
			clientPermissionIds: []
		}
	});

	const params = new URLSearchParams({
		client_id: client.id,
		response_type: 'code',
		scope: 'users:read admin-access:write',
		resource: `${baseURL}/api`,
		redirect_uri: client.callbackUrl,
		state: 'nXx-6Qr-owc1SHBa'
	});
	// A grant with admin access outlives the session, so the passkey is confirmed before the consent screen
	await (await passkeyUtil.init(page)).addPasskey();
	await page.goto(`/authorize?${params.toString()}`);
	await page.getByRole('button', { name: 'Continue with passkey' }).click();

	const warning = page.getByText('This app can gain full admin access');
	await expect(warning).toBeVisible();
	// Deselecting the scope takes the risk away
	await page
		.getByTestId('scopes')
		.getByRole('checkbox', { name: /^Admin access/ })
		.click();
	await expect(warning).toHaveCount(0);
});
