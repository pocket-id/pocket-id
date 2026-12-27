import test, { expect, Page } from '@playwright/test';
import * as jose from 'jose';
import { oidcClients, userGroups } from '../data';
import { cleanupBackend } from '../utils/cleanup.util';
import * as oidcUtil from '../utils/oidc.util';
import { saveUnsavedChanges, unsavedChangesBar } from '../utils/unsaved-changes.util';

test.beforeEach(async () => await cleanupBackend());

// Untouched advanced settings start tucked away, so tests open the visible disclosure first
async function openAdvanced(page: Page) {
	const trigger = page.getByRole('button', { name: /^Advanced/ });
	if ((await trigger.getAttribute('aria-expanded')) !== 'true') await trigger.click();
}

// ICON_LIBRARY_URL is fixed when the backend starts, so other states are simulated in the public configuration
async function stubIconLibrary(page: Page, iconLibrary: 'custom' | 'disabled') {
	await page.route('**/api/application-configuration', async (route) => {
		const response = await route.fetch();
		const config = (await response.json()) as { key: string; value: string }[];
		await route.fulfill({
			response,
			json: config.map((entry) =>
				entry.key === 'iconLibrary' ? { ...entry, value: iconLibrary } : entry
			)
		});
	});
}

test.describe('Create client', () => {
	async function createClientTest(page: Page, clientId?: string) {
		const oidcClient = oidcClients.pingvinShare;
		await page.goto('/settings/admin/clients');
		await page.getByRole('button', { name: 'Add client' }).click();

		const sheet = page.getByRole('dialog', { name: 'Add client' });
		await sheet.getByLabel('Name').fill(oidcClient.name);
		await sheet.getByLabel('Callback URL').fill(oidcClient.callbackUrl);

		if (clientId) {
			await sheet.getByRole('button', { name: 'Set a custom client ID' }).click();
			await sheet.getByLabel('Client ID').fill(clientId);
		}

		await sheet.getByRole('button', { name: 'Create client' }).click();

		await expect(page.locator('[data-type="success"]')).toHaveText(`${oidcClient.name} created`);

		const resolvedClientId = (await page.getByTestId('client-id').innerText()).trim();
		const createdSecret = (await page.getByTestId('created-client-secret').innerText()).trim();
		expect(createdSecret).toMatch(/^pid_cs_[A-Za-z0-9]{32}$/);

		if (clientId) {
			expect(resolvedClientId).toBe(clientId);
		} else {
			expect(resolvedClientId).toMatch(/^[\w-]{36}$/);
		}

		await expect(page.getByLabel('Name')).toHaveValue(oidcClient.name);
		await expect(page.getByTestId('callback-url-1')).toHaveText(oidcClient.callbackUrl);

		// More callback URLs are added on the details page
		await page.getByTestId('callback-url-input').fill(oidcClient.secondCallbackUrl);
		await page.getByTestId('callback-url-input').press('Enter');
		await saveUnsavedChanges(page);
		await expect(page.getByTestId('callback-url-1')).toHaveText(oidcClient.secondCallbackUrl);
		await expect(page.getByTestId('callback-url-2')).toHaveText(oidcClient.callbackUrl);

		// The generated value is available on the creation page and is forgotten after a reload
		await page.reload();
		await expect(page.getByText(createdSecret, { exact: true })).toHaveCount(0);
		await page.getByRole('tab', { name: 'Credentials' }).click();
		await expect(page.getByTestId('client-secret-row')).toHaveCount(1);
		await expect(page.getByTestId('client-secret')).toHaveText(
			`${createdSecret.slice(0, 11)}••••••••`
		);
	}

	test('with auto-generated client ID', async ({ page }) => {
		await createClientTest(page);
	});

	test('with custom client ID', async ({ page }) => {
		await createClientTest(page, '123e4567-e89b-12d3-a456-426614174000');
	});
});

test('Edit client', async ({ page }) => {
	const oidcClient = oidcClients.nextcloud;
	await page.goto(`/settings/admin/clients/${oidcClient.id}`);

	await page.getByLabel('Name').fill('Nextcloud updated');
	await page.getByRole('textbox', { name: 'Notes' }).fill('Updated notes');
	await page.getByTestId('callback-url-1').getByRole('button').click();
	await page.getByTestId('callback-url-input').fill('http://nextcloud-updated/auth/callback');
	await page.getByTestId('callback-url-input').press('Enter');
	await page.setInputFiles('#client-logo-light', 'resources/images/cloud-logo.png');
	await page.setInputFiles('#client-logo-dark', 'resources/images/cloud-logo.png');
	await page.getByLabel('Launch URL').fill(oidcClient.launchURL);
	await saveUnsavedChanges(page);
	await expect(page.getByRole('img', { name: 'Nextcloud updated logo' }).first()).toBeVisible();
	await page.request
		.get(`/api/clients/${oidcClient.id}/logo`)
		.then((res) => expect.soft(res.status()).toBe(200));
});

// A cleared optional field must reach the server as null, because a merge patch keeps every field it leaves out
test('Clear the launch URL of a client', async ({ page }) => {
	const oidcClient = oidcClients.nextcloud;
	await page.request.patch(`/api/admin/clients/${oidcClient.id}`, {
		data: { launchURL: oidcClient.launchURL }
	});
	await page.goto(`/settings/admin/clients/${oidcClient.id}`);

	await page.getByLabel('Launch URL').fill('');
	await saveUnsavedChanges(page);

	const client = await (await page.request.get(`/api/admin/clients/${oidcClient.id}`)).json();
	expect(client.launchURL).toBeNull();
});

// Clients from before the API refused duplicate callback URLs can still have them, which used to crash the page
test('Remove a duplicate callback URL', async ({ page }) => {
	const { id, callbackUrl } = oidcClients.nextcloud;
	await page.route(`**/api/admin/clients/${id}`, async (route) => {
		const response = await route.fetch();
		const client = await response.json();
		await route.fulfill({ json: { ...client, callbackURLs: [callbackUrl, callbackUrl] } });
	});
	await page.goto(`/settings/admin/clients/${id}`);

	await page.getByTestId('callback-url-2').getByRole('button').click();

	await expect(page.getByTestId('callback-url-1')).toHaveText(callbackUrl);
	await expect(page.getByTestId('callback-url-2')).not.toBeVisible();
});

const logoField = (page: Page) => page.getByRole('group', { name: 'Logo', exact: true });

test('Upload client logo from the logo picker', async ({ page }) => {
	const oidcClient = oidcClients.nextcloud;
	await page.route('**/api/admin/logo-presets*', (route) => route.fulfill({ json: [] }));
	await page.goto(`/settings/admin/clients/${oidcClient.id}`);

	const uploadLogo = async (variant: 'light' | 'dark') => {
		const fileChooser = page.waitForEvent('filechooser');
		await page.getByRole('button', { name: `Upload ${variant} logo` }).click();
		await (await fileChooser).setFiles('resources/images/cloud-logo.png');
	};

	// The picker stays open and pre-selects the current logo tile, which shows each upload in its theme
	await page.getByRole('button', { name: 'Choose logo' }).click();
	await uploadLogo('dark');
	const customTile = page.getByRole('option', { name: 'Current logo' });
	const customTileImages = customTile.locator('img');
	await expect(customTile).toHaveAttribute('aria-selected', 'true');
	await expect(customTileImages.nth(1)).toHaveAttribute('src', /^blob:/);
	await expect(customTileImages.nth(0)).not.toHaveAttribute('src', /^blob:/);

	await uploadLogo('light');
	await expect(customTileImages.nth(0)).toHaveAttribute('src', /^blob:/);

	// The light swatch shows the light upload
	await page.keyboard.press('Escape');
	const preview = logoField(page).getByRole('img', { name: 'Nextcloud logo' });
	await expect(preview).toHaveCount(1);
	await expect(preview).toHaveAttribute('src', /^blob:/);

	await saveUnsavedChanges(page);
	for (const light of [true, false]) {
		await page.request
			.get(`/api/clients/${oidcClient.id}/logo?light=${light}`)
			.then((res) => expect.soft(res.status()).toBe(200));
	}
});

test('A single client logo shows in both themes', async ({ page }) => {
	const oidcClient = oidcClients.immich;
	await page.route('**/api/admin/logo-presets*', (route) => route.fulfill({ json: [] }));
	await page.goto(`/settings/admin/clients/${oidcClient.id}`);

	// Upload only a dark logo while the page is in light mode
	await page.getByRole('button', { name: 'Choose logo' }).click();
	const fileChooser = page.waitForEvent('filechooser');
	await page.getByRole('button', { name: 'Upload dark logo' }).click();
	await (await fileChooser).setFiles('resources/images/cloud-logo.png');

	// The light half of the current logo tile and the light swatch fall back to the dark logo
	const currentTileImages = page.getByRole('option', { name: 'Current logo' }).locator('img');
	await expect(currentTileImages.nth(0)).toHaveAttribute('src', /^blob:/);
	await expect(currentTileImages.nth(1)).toHaveAttribute('src', /^blob:/);
	await page.keyboard.press('Escape');
	await expect(
		logoField(page).getByRole('img', { name: `${oidcClient.name} logo` })
	).toHaveAttribute('src', /^blob:/);

	// After saving, the light logo URL serves the dark logo and the client list shows it
	await saveUnsavedChanges(page);
	const response = await page.request.get(`/api/clients/${oidcClient.id}/logo?light=true`);
	expect(response.status()).toBe(200);

	await page.goto('/settings/admin/clients');
	await expect(page.getByRole('img', { name: `${oidcClient.name} logo` })).toBeVisible();
});

test('Pick client logo from the icon library', async ({ page }) => {
	const oidcClient = oidcClients.nextcloud;
	const cdnBaseUrl = 'https://cdn.jsdelivr.net/gh/selfhst/icons@main';
	const nextcloud = {
		name: 'Nextcloud',
		reference: 'nextcloud',
		logoUrl: `${cdnBaseUrl}/svg/nextcloud.svg`,
		darkLogoUrl: `${cdnBaseUrl}/svg/nextcloud-light.svg`
	};
	const otherApp = {
		name: '2FAuth',
		reference: '2fauth',
		logoUrl: `${cdnBaseUrl}/svg/2fauth.svg`,
		darkLogoUrl: null
	};

	// Stub the icon index and the CDN so the test doesn't depend on jsDelivr
	// Nextcloud is only found by searching for it, like most icons that aren't at the start of the alphabet
	const searchTerms: (string | null)[] = [];
	await page.route('**/api/admin/logo-presets*', async (route) => {
		const search = new URL(route.request().url()).searchParams.get('search');
		searchTerms.push(search);
		await route.fulfill({ json: search?.startsWith('next') ? [nextcloud] : [otherApp] });
	});
	await page.route(`${cdnBaseUrl}/**`, (route) =>
		route.fulfill({
			contentType: 'image/svg+xml',
			body: '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1"/>'
		})
	);

	// Answer the save with the stored client so the backend doesn't download the icons
	await page.route(`**/api/admin/clients/${oidcClient.id}`, async (route) => {
		if (route.request().method() !== 'PATCH') return route.fallback();
		await route.fulfill({ response: await route.fetch({ method: 'GET' }) });
	});

	await page.goto(`/settings/admin/clients/${oidcClient.id}`);
	await page.getByRole('button', { name: 'Choose logo' }).click();

	// The search starts empty and lists the icon library
	const searchInput = page.getByRole('combobox', { name: 'Search icons or paste an image URL' });
	await expect(searchInput).toHaveValue('');
	await expect(page.getByRole('option', { name: otherApp.name })).toBeVisible();
	expect(searchTerms).toEqual(['']);
	await expect(page.getByText('Icons by selfh.st')).toBeVisible();

	await searchInput.fill('nextcloud');
	await page.getByRole('option', { name: nextcloud.name, exact: true }).click();
	await expect(logoField(page).getByRole('img', { name: 'Nextcloud logo' })).toHaveAttribute(
		'src',
		nextcloud.logoUrl
	);

	// Before saving, the reopened picker shows the picked icon as the selected current logo even though the search no longer finds it
	await page.getByRole('button', { name: 'Choose logo' }).click();
	await expect(page.getByRole('option', { name: otherApp.name })).toBeVisible();
	const currentTile = page.getByRole('option', { name: 'Current logo' });
	await expect(currentTile).toHaveAttribute('aria-selected', 'true');
	await expect(currentTile.locator('img').nth(0)).toHaveAttribute('src', nextcloud.logoUrl);
	await expect(currentTile.locator('img').nth(1)).toHaveAttribute('src', nextcloud.darkLogoUrl);
	await page.keyboard.press('Escape');

	const updateRequest = page.waitForRequest(
		(req) => req.method() === 'PATCH' && req.url().endsWith(`/api/admin/clients/${oidcClient.id}`)
	);
	await saveUnsavedChanges(page);

	const body = (await updateRequest).postDataJSON();
	expect(body.logoUrl).toBe(nextcloud.logoUrl);
	expect(body.darkLogoUrl).toBe(nextcloud.darkLogoUrl);
});

test('Icon library keeps the color icon for dark mode unless it blends into the background', async ({
	page
}) => {
	const cdnBaseUrl = 'https://cdn.jsdelivr.net/gh/selfhst/icons@main';
	const preset = (name: string, reference: string) => ({
		name,
		reference,
		logoUrl: `${cdnBaseUrl}/svg/${reference}.svg`,
		darkLogoUrl: `${cdnBaseUrl}/svg/${reference}-light.svg`
	});
	const blueApp = preset('Blue App', 'blue-app');
	const blackApp = preset('Black App', 'black-app');

	await page.route('**/api/admin/logo-presets*', (route) =>
		route.fulfill({ json: [blueApp, blackApp] })
	);
	// The CDN sends the CORS header the picker needs to read the pixels of an icon
	await page.route(`${cdnBaseUrl}/**`, (route) =>
		route.fulfill({
			contentType: 'image/svg+xml',
			headers: { 'access-control-allow-origin': '*' },
			body: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1"><rect width="1" height="1" fill="${route.request().url() === blackApp.logoUrl ? '#000' : '#0082c9'}"/></svg>`
		})
	);

	await page.goto(`/settings/admin/clients/${oidcClients.nextcloud.id}`);
	await page.getByRole('button', { name: 'Choose logo' }).click();

	// The dark half of a tile shows the logo that picking the icon sets for dark mode
	const darkHalf = (name: string) => page.getByRole('option', { name }).locator('img').nth(1);
	await expect(darkHalf(blueApp.name)).toHaveAttribute('src', blueApp.logoUrl);
	await expect(darkHalf(blackApp.name)).toHaveAttribute('src', blackApp.darkLogoUrl);
});

test('Paste an image URL into the client logo picker', async ({ page }) => {
	const oidcClient = oidcClients.nextcloud;
	const darkLogoUrl = 'https://example.com/nextcloud-dark.svg';

	// Fail the test if a pasted URL is ever sent as an icon search
	const searchTerms: (string | null)[] = [];
	await page.route('**/api/admin/logo-presets*', async (route) => {
		searchTerms.push(new URL(route.request().url()).searchParams.get('search'));
		await route.fulfill({ json: [] });
	});
	await page.route(darkLogoUrl, (route) =>
		route.fulfill({
			contentType: 'image/svg+xml',
			body: '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1"/>'
		})
	);

	// Answer the save with the stored client so the backend doesn't download the image
	await page.route(`**/api/admin/clients/${oidcClient.id}`, async (route) => {
		if (route.request().method() !== 'PATCH') return route.fallback();
		await route.fulfill({ response: await route.fetch({ method: 'GET' }) });
	});

	await page.goto(`/settings/admin/clients/${oidcClient.id}`);

	// Each half of the URL tile replaces only its own variant
	await page.getByRole('button', { name: 'Choose logo' }).click();
	await page
		.getByRole('combobox', { name: 'Search icons or paste an image URL' })
		.fill(darkLogoUrl);
	await page.getByRole('button', { name: 'Use as dark logo' }).click();

	// The search resets and the current logo tile shows the URL in the dark half
	await expect(
		page.getByRole('combobox', { name: 'Search icons or paste an image URL' })
	).toHaveValue('');
	await expect(
		page.getByRole('option', { name: 'Current logo' }).locator('img').nth(1)
	).toHaveAttribute('src', darkLogoUrl);
	await page.keyboard.press('Escape');

	const updateRequest = page.waitForRequest(
		(req) => req.method() === 'PATCH' && req.url().endsWith(`/api/admin/clients/${oidcClient.id}`)
	);
	await saveUnsavedChanges(page);

	const body = (await updateRequest).postDataJSON();
	expect(body.darkLogoUrl).toBe(darkLogoUrl);
	expect(body.logoUrl).toBeFalsy();
	expect(searchTerms).not.toContain(darkLogoUrl);
});

test('Client logo picker stays fully visible when reopened', async ({ page }) => {
	const presets = Array.from({ length: 30 }, (_, i) => ({
		name: `App ${i}`,
		reference: `app-${i}`,
		logoUrl: `https://example.com/app-${i}.svg`,
		darkLogoUrl: null
	}));
	await page.route('**/api/admin/logo-presets*', (route) => route.fulfill({ json: presets }));

	// A short viewport leaves too little room below the button for the picker
	const viewportHeight = 760;
	await page.setViewportSize({ width: 1100, height: viewportHeight });
	await page.goto(`/settings/admin/clients/${oidcClients.nextcloud.id}`);

	const button = page.getByRole('button', { name: 'Choose logo' });
	const picker = page.locator('[data-slot="popover-content"]');
	const expectPickerInViewport = async () => {
		await expect(page.getByRole('option', { name: 'App 0' })).toBeVisible();
		await expect(async () => {
			const box = await picker.boundingBox();
			expect(box!.y).toBeGreaterThanOrEqual(0);
			expect(box!.y + box!.height).toBeLessThanOrEqual(viewportHeight);
		}).toPass();
	};

	await button.click();
	await expectPickerInViewport();

	// Reopening with results still in state used to scroll the page towards the unpositioned popover
	await page.getByRole('combobox', { name: 'Search icons or paste an image URL' }).fill('');
	await page.keyboard.press('Escape');
	await expect(picker).toHaveCount(0);
	await button.click();
	await expectPickerInViewport();
});

test('Custom icon library hides the selfh.st credit', async ({ page }) => {
	await stubIconLibrary(page, 'custom');

	// The credit is only shown next to icons, so the custom library has to return one
	const preset = {
		name: 'Custom App',
		reference: 'custom-app',
		logoUrl: 'https://example.com/custom-app.svg',
		darkLogoUrl: null
	};
	await page.route('**/api/admin/logo-presets*', (route) => route.fulfill({ json: [preset] }));

	await page.goto(`/settings/admin/clients/${oidcClients.nextcloud.id}`);
	await page.getByRole('button', { name: 'Choose logo' }).click();

	await expect(page.getByRole('option', { name: preset.name })).toBeVisible();
	await expect(page.getByText('Icons by selfh.st')).toHaveCount(0);
});

test('Disabled icon library only accepts image URLs', async ({ page }) => {
	await stubIconLibrary(page, 'disabled');

	// Fail the test if the picker searches the disabled icon library
	let searched = false;
	await page.route('**/api/admin/logo-presets*', async (route) => {
		searched = true;
		await route.fulfill({ json: [] });
	});

	await page.goto(`/settings/admin/clients/${oidcClients.nextcloud.id}`);
	await page.getByRole('button', { name: 'Choose logo' }).click();
	await page
		.getByRole('combobox', { name: 'Paste an image URL' })
		.fill('https://example.com/logo.svg');
	await expect(page.getByRole('button', { name: 'Use as light logo' })).toBeVisible();
	await expect(page.getByText('Icons by selfh.st')).toHaveCount(0);
	expect(searched).toBe(false);
});

test('Displays client endpoints from discovery configuration', async ({ page }) => {
	const oidcConfiguration = {
		issuer: 'https://id.example.com',
		authorization_endpoint: 'https://id.example.com/authorize',
		token_endpoint: 'http://pocket-id:1411/api/oidc/token',
		userinfo_endpoint: 'http://pocket-id:1411/api/oidc/userinfo',
		end_session_endpoint: 'https://id.example.com/api/oidc/end-session',
		jwks_uri: 'http://pocket-id:1411/.well-known/jwks.json',
		id_token_signing_alg_values_supported: ['RS256']
	};

	await page.route('**/.well-known/openid-configuration', async (route) => {
		await route.fulfill({ json: oidcConfiguration });
	});
	await page.goto(`/settings/admin/clients/${oidcClients.nextcloud.id}`);
	await page.getByRole('button', { name: 'Show all endpoints' }).click();

	await expect(page.getByText(oidcConfiguration.token_endpoint, { exact: true })).toBeVisible();
	await expect(page.getByText(oidcConfiguration.userinfo_endpoint, { exact: true })).toBeVisible();
	await expect(page.getByText(oidcConfiguration.jwks_uri, { exact: true })).toBeVisible();
});

test('Update client token lifetimes', async ({ page }) => {
	await page.goto(`/settings/admin/clients/${oidcClients.nextcloud.id}`);
	await openAdvanced(page);

	const accessLifetime = page.getByLabel('Access token lifetime', { exact: true });
	const accessUnit = page.getByLabel('Access token lifetime unit');
	const refreshLifetime = page.getByLabel('Refresh token inactivity timeout', { exact: true });
	const refreshUnit = page.getByLabel('Refresh token inactivity timeout unit');

	await expect(accessLifetime).toHaveValue('1');
	await expect(accessUnit).toHaveText('Hours');
	await expect(refreshLifetime).toHaveValue('30');
	await expect(refreshUnit).toHaveText('Days');

	await accessUnit.click();
	await page.getByRole('option', { name: 'Minutes' }).click();
	await expect(accessLifetime).toHaveValue('60');
	await accessLifetime.fill('90');

	await refreshUnit.click();
	await page.getByRole('option', { name: 'Hours' }).click();
	await expect(refreshLifetime).toHaveValue('720');
	await refreshLifetime.fill('336');

	await saveUnsavedChanges(page);

	// Changed lifetimes keep Advanced open after the reload
	await page.reload();
	await expect(accessLifetime).toHaveValue('90');
	await expect(accessUnit).toHaveText('Minutes');
	await expect(refreshLifetime).toHaveValue('14');
	await expect(refreshUnit).toHaveText('Days');

	await accessLifetime.fill('0');
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByText('Token lifetime must be at least 1 minute.')).toBeVisible();

	await accessLifetime.fill('525601');
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByText('Token lifetime cannot exceed 365 days.')).toBeVisible();

	await accessLifetime.fill('1.5');
	await page.getByRole('button', { name: 'Save', exact: true }).click();
	await expect(page.getByText('Token lifetime must use whole-minute increments.')).toBeVisible();

	// Resetting to the defaults is the same as typing them
	await page.getByRole('button', { name: 'Reset Access token lifetime to default' }).click();
	await page
		.getByRole('button', { name: 'Reset Refresh token inactivity timeout to default' })
		.click();
	await expect(accessLifetime).toHaveValue('1');
	await expect(refreshLifetime).toHaveValue('30');
	await saveUnsavedChanges(page);
});

test('Change the signing algorithm of a client', async ({ page }) => {
	const oidcClient = oidcClients.nextcloud;
	await page.goto(`/settings/admin/clients/${oidcClient.id}`);
	await openAdvanced(page);

	const algorithm = page.getByRole('combobox', { name: 'Signing algorithm' });
	await expect(algorithm).toHaveText('Default (RS256)');
	await algorithm.click();
	await page.getByRole('option', { name: /^ML-DSA-65/ }).click();
	await expect(
		page.getByText('Only recent OpenID Connect libraries can verify ML-DSA tokens.')
	).toBeVisible();
	await saveUnsavedChanges(page);

	// A chosen algorithm keeps Advanced open after the reload
	await page.reload();
	await expect(algorithm).toHaveText('ML-DSA-65');
	let client = await (await page.request.get(`/api/admin/clients/${oidcClient.id}`)).json();
	expect(client.tokenSigningAlg).toBe('ML-DSA-65');

	await page.getByRole('button', { name: 'Reset Signing algorithm to default' }).click();
	await expect(algorithm).toHaveText('Default (RS256)');
	await saveUnsavedChanges(page);
	client = await (await page.request.get(`/api/admin/clients/${oidcClient.id}`)).json();
	expect(client.tokenSigningAlg).toBe('');
});

test('Save client details and token lifetimes together', async ({ page }) => {
	const client = oidcClients.nextcloud;
	await page.goto(`/settings/admin/clients/${client.id}`);

	await openAdvanced(page);
	const name = page.getByLabel('Name');
	const accessLifetime = page.getByLabel('Access token lifetime', { exact: true });
	await name.fill('Nextcloud with custom lifetime');
	await accessLifetime.fill('2');
	await page.getByRole('button', { name: 'Discard', exact: true }).click();
	await expect(name).toHaveValue(client.name);
	await expect(accessLifetime).toHaveValue('1');

	await name.fill('Nextcloud with custom lifetime');
	await accessLifetime.fill('2');

	await saveUnsavedChanges(page);

	await page.reload();
	await expect(name).toHaveValue('Nextcloud with custom lifetime');
	await expect(accessLifetime).toHaveValue('2');
});

test('Update client federated credentials', async ({ page }) => {
	const client = oidcClients.nextcloud;
	await page.goto(`/settings/admin/clients/${client.id}#credentials`);
	await openAdvanced(page);

	const card = page.getByTestId('federated-credentials');
	await page.getByRole('button', { name: 'Add credential' }).first().click();
	await card.getByLabel('Issuer').fill('https://issuer.example.com');
	await card.getByLabel('Subject').fill('workload-client');
	await card.getByLabel('Audience').fill('https://pocket-id.example.com');

	const cardUpdate = page.waitForResponse(
		(response) =>
			response.request().method() === 'PATCH' &&
			response.url().endsWith(`/api/admin/clients/${client.id}`)
	);
	await saveUnsavedChanges(page);
	expect((await cardUpdate).ok()).toBeTruthy();

	await page.reload();
	await expect(card.getByLabel('Issuer')).toHaveValue('https://issuer.example.com');
	await expect(card.getByLabel('Subject')).toHaveValue('workload-client');
	await expect(card.getByLabel('Audience')).toHaveValue('https://pocket-id.example.com');

	await card.getByRole('radio', { name: 'Public keys' }).click();
	await page.getByRole('button', { name: 'Add credential' }).click();
	await expect(card.getByLabel('Issuer')).toHaveCount(2);
	await page.getByRole('button', { name: 'Discard', exact: true }).click();
	await expect(card.getByLabel('Issuer')).toHaveCount(1);
	await expect(card.getByRole('radio', { name: 'JWKS URL' })).toBeChecked();

	// Saving the main client form must preserve credentials managed by the separate card
	await page.locator('[role="tab"][data-value="general"]').click();
	await page
		.getByRole('textbox', { name: 'Notes' })
		.fill('Updated without replacing federated credentials');
	const formUpdate = page.waitForResponse(
		(response) =>
			response.request().method() === 'PATCH' &&
			response.url().endsWith(`/api/admin/clients/${client.id}`)
	);
	await saveUnsavedChanges(page);
	expect((await formUpdate).ok()).toBeTruthy();

	await page.goto(`/settings/admin/clients/${client.id}#credentials`);
	await expect(card.getByLabel('Issuer')).toHaveValue('https://issuer.example.com');
});

test('Update client federated credentials with public keys', async ({ page }) => {
	const client = oidcClients.nextcloud;
	const issuer = 'https://agent.example.com';
	const audience = 'api://agent-test';

	async function generatePublicJwk(kid: string) {
		const { publicKey, privateKey } = await jose.generateKeyPair('ES256', { extractable: true });
		return { privateKey, jwk: { ...(await jose.exportJWK(publicKey)), kid, alg: 'ES256' } };
	}

	const first = await generatePublicJwk('agent-key-1');
	const second = await generatePublicJwk('agent-key-2');
	const third = await generatePublicJwk('agent-key-3');

	await page.goto(`/settings/admin/clients/${client.id}#credentials`);
	await openAdvanced(page);

	const card = page.getByTestId('federated-credentials');
	await page.getByRole('button', { name: 'Add credential' }).first().click();
	await card.getByLabel('Issuer').fill(issuer);
	await card.getByLabel('Audience').fill(audience);
	await card.getByRole('radio', { name: 'Public keys' }).click();

	const pasteInput = card.getByLabel('Public key', { exact: true });
	const addKeyButton = card.getByRole('button', { name: 'Add public key' });
	const publicKeys = card.getByTestId('federated-identity-public-key');
	const saveButton = page.getByRole('button', { name: 'Save', exact: true });
	const waitForClientUpdate = () =>
		page.waitForResponse(
			(response) =>
				response.request().method() === 'PATCH' &&
				response.url().endsWith(`/api/admin/clients/${client.id}`)
		);

	// A single JWK is imported as one key
	await pasteInput.fill(JSON.stringify(first.jwk));
	await addKeyButton.click();
	await expect(publicKeys).toHaveCount(1);
	await expect(publicKeys.first()).toContainText('agent-key-1');

	// A JWKS is imported as one key per entry
	await pasteInput.fill(JSON.stringify({ keys: [second.jwk, third.jwk] }));
	await addKeyButton.click();
	await expect(publicKeys).toHaveCount(3);

	// Private keys pass the JSON-only importer but are rejected by the backend
	await pasteInput.fill(JSON.stringify(await jose.exportJWK(first.privateKey)));
	await addKeyButton.click();
	await expect(publicKeys).toHaveCount(4);
	const privateKeyUpdate = waitForClientUpdate();
	await saveButton.click();
	expect((await privateKeyUpdate).status()).toBe(400);
	await expect(unsavedChangesBar(page).getByText(/private key material/)).toBeVisible();
	await publicKeys.last().getByRole('button').click();
	await expect(publicKeys).toHaveCount(3);

	// Keys without a key ID pass the JSON-only importer but are rejected by the backend
	const { kid, ...withoutKeyId } = third.jwk;
	await pasteInput.fill(JSON.stringify(withoutKeyId));
	await addKeyButton.click();
	await expect(publicKeys).toHaveCount(4);
	const missingKeyIdUpdate = waitForClientUpdate();
	await saveButton.click();
	expect((await missingKeyIdUpdate).status()).toBe(400);
	await expect(unsavedChangesBar(page).getByText(/missing the "kid" property/)).toBeVisible();
	await publicKeys.last().getByRole('button').click();
	await expect(publicKeys).toHaveCount(3);

	await card.getByRole('button', { name: `Remove public key ${third.jwk.kid}` }).click();
	await expect(publicKeys).toHaveCount(2);

	const cardUpdate = waitForClientUpdate();
	await saveUnsavedChanges(page);
	expect((await cardUpdate).ok()).toBeTruthy();

	await page.reload();
	await expect(card.getByRole('radio', { name: 'Public keys' })).toBeChecked();
	await expect(publicKeys).toHaveCount(2);
	await expect(publicKeys.first()).toContainText('agent-key-1');

	// The stored keys authenticate a client assertion signed with the matching private key
	async function authenticateWithAssertion(key: CryptoKey, keyId: string, jti: string) {
		const assertion = await new jose.SignJWT({})
			.setProtectedHeader({ alg: 'ES256', kid: keyId })
			.setIssuer(issuer)
			.setSubject(client.id)
			.setAudience(audience)
			.setJti(jti)
			.setIssuedAt()
			.setExpirationTime('5m')
			.sign(key);

		return oidcUtil.exchangeCode(page, {
			grant_type: 'client_credentials',
			client_id: client.id,
			client_assertion_type: 'urn:ietf:params:oauth:client-assertion-type:jwt-bearer',
			client_assertion: assertion
		});
	}

	for (const key of [first, second]) {
		const res = await authenticateWithAssertion(
			key.privateKey,
			key.jwk.kid,
			`assertion-${key.jwk.kid}`
		);
		expect(res.access_token).toBeTruthy();
	}

	// The key that was removed can no longer authenticate the client
	const res = await authenticateWithAssertion(third.privateKey, third.jwk.kid, 'assertion-removed');
	expect(res.access_token).toBeFalsy();
});

test('Create and delete client secrets', async ({ page }) => {
	const oidcClient = oidcClients.nextcloud;
	await page.goto(`/settings/admin/clients/${oidcClient.id}#credentials`);

	// The seeded client already has the secret the other tests authenticate with
	await expect(page.getByTestId('client-secret-row')).toHaveCount(1);

	await page.getByRole('button', { name: 'Generate secret', exact: true }).click();
	await page.getByRole('dialog').getByRole('button', { name: 'Generate secret' }).click();
	await expect(page.locator('[data-type="success"]')).toHaveText('New client secret generated');

	// The new secret is the only one whose value is shown in full, and only until the page is left
	await expect(page.getByTestId('client-secret-row')).toHaveCount(2);
	const createdSecret = (await page.getByTestId('new-client-secret').innerText()).trim();
	expect(createdSecret).toMatch(/^pid_cs_[A-Za-z0-9]{32}$/);

	// Both secrets authenticate the client, so it can be rotated without downtime
	for (const secret of [oidcClient.secret, createdSecret]) {
		const res = await oidcUtil.exchangeCode(page, {
			grant_type: 'client_credentials',
			client_id: oidcClient.id,
			client_secret: secret
		});
		expect(res.access_token).toBeTruthy();
	}

	// After a reload only the stored prefix is left
	await page.reload();
	const prefix = createdSecret.substring(0, 11);
	await expect(page.getByTestId('new-client-secret')).toHaveCount(0);
	await expect(page.getByTestId('client-secret').filter({ hasText: prefix })).toHaveText(
		`${prefix}••••••••`
	);

	await page.getByRole('button', { name: `Delete secret ${prefix}`, exact: true }).click();
	await page.getByRole('alertdialog').getByRole('button', { name: 'Delete secret' }).click();
	await expect(page.locator('[data-type="success"]')).toHaveText('Client secret deleted');
	await expect(page.getByTestId('client-secret-row')).toHaveCount(1);

	// The deleted secret can no longer authenticate the client
	const res = await oidcUtil.exchangeCode(page, {
		grant_type: 'client_credentials',
		client_id: oidcClient.id,
		client_secret: createdSecret
	});
	expect(res.access_token).toBeFalsy();
});

test('Client secrets can be created with an expiration', async ({ page }) => {
	const oidcClient = oidcClients.nextcloud;
	await page.goto(`/settings/admin/clients/${oidcClient.id}#credentials`);

	await page.getByRole('button', { name: 'Generate secret', exact: true }).click();
	const dialog = page.getByRole('dialog');
	await dialog.getByLabel('Expires after').click();
	await page.getByRole('option', { name: '90 days' }).click();
	await dialog.getByRole('button', { name: 'Generate secret' }).click();

	await expect(page.locator('[data-type="success"]')).toHaveText('New client secret generated');

	const secrets = await page.request
		.get(`/api/admin/clients/${oidcClient.id}/secrets`)
		.then((r) => r.json());
	expect(secrets).toHaveLength(2);

	const expiresAt = new Date(secrets[1].expiresAt).getTime();
	const expected = Date.now() + 90 * 24 * 60 * 60 * 1000;
	expect(Math.abs(expiresAt - expected)).toBeLessThan(5 * 60 * 1000);
	expect(secrets[1].isActive).toBe(true);
});

test('Delete client', async ({ page }) => {
	const oidcClient = oidcClients.nextcloud;
	await page.goto('/settings/admin/clients');

	await page
		.getByRole('row', { name: oidcClient.name })
		.getByRole('button', { name: /^Actions for / })
		.click();

	await page.getByRole('menuitem', { name: 'Delete', exact: true }).click();

	await page.getByRole('alertdialog').getByRole('button', { name: 'Delete client' }).click();

	await expect(page.locator('[data-type="success"]')).toHaveText(`${oidcClient.name} deleted`);
	await expect(page.getByRole('row', { name: oidcClient.name })).not.toBeVisible();
});

test('Delete client from the details page', async ({ page }) => {
	const oidcClient = oidcClients.nextcloud;
	await page.goto(`/settings/admin/clients/${oidcClient.id}`);

	await page.getByRole('button', { name: 'More actions' }).click();
	await page.getByRole('menuitem', { name: 'Delete client', exact: true }).click();
	await page.getByRole('alertdialog').getByRole('button', { name: 'Delete client' }).click();

	await expect(page.locator('[data-type="success"]')).toHaveText(`${oidcClient.name} deleted`);
	await page.waitForURL((url) => url.pathname === '/settings/admin/clients');
	await expect(page.getByRole('row', { name: oidcClient.name })).not.toBeVisible();
});

test('Disable and enable client', async ({ page }) => {
	const oidcClient = oidcClients.nextcloud;
	const authorizeURL = `/authorize?${new URLSearchParams({
		client_id: oidcClient.id,
		response_type: 'code',
		scope: 'openid profile email',
		redirect_uri: oidcClient.callbackUrl,
		state: 'disabled-client'
	})}`;
	await page.goto(`/settings/admin/clients/${oidcClient.id}`);

	await page.getByRole('button', { name: 'More actions' }).click();
	await page.getByRole('menuitem', { name: 'Disable client', exact: true }).click();
	await page.getByRole('alertdialog').getByRole('button', { name: 'Disable client' }).click();
	await expect(page.locator('[data-type="success"]')).toHaveText(`${oidcClient.name} disabled`);
	await expect(page.getByText('Disabled', { exact: true })).toBeVisible();

	await page.goto(authorizeURL);
	await expect(
		page
			.getByRole('paragraph')
			.filter({ hasText: 'This app has been disabled by an administrator' })
	).toBeVisible();

	await page.goto(`/settings/admin/clients/${oidcClient.id}`);
	await page.getByRole('button', { name: 'Enable client' }).click();
	await expect(page.locator('[data-type="success"]')).toHaveText(`${oidcClient.name} enabled`);

	const callbackURL = await oidcUtil.interceptCallbackRedirect(
		page,
		new URL(oidcClient.callbackUrl).pathname,
		() => page.goto(authorizeURL).then(() => undefined)
	);
	expect(callbackURL.searchParams.get('code')).toBeTruthy();
});

test('Sort and filter clients by status', async ({ page, request }) => {
	const disabledClient = oidcClients.immich;
	const client = await (await request.get(`/api/admin/clients/${disabledClient.id}`)).json();
	expect(
		(
			await request.put(`/api/admin/clients/${client.id}`, {
				data: { ...client, disabled: true }
			})
		).ok()
	).toBeTruthy();

	await page.goto('/settings/admin/clients');
	await expect(
		page.getByRole('row', { name: disabledClient.name }).getByText('Disabled', { exact: true })
	).toBeVisible();

	// Sorting descending puts disabled clients first
	const statusSort = page.getByRole('columnheader', { name: 'Status' }).getByRole('button');
	await statusSort.click();
	await expect(page.getByRole('columnheader', { name: 'Status' })).toHaveAttribute(
		'aria-sort',
		'ascending'
	);
	await statusSort.click();
	await expect(page.getByRole('row').nth(1)).toContainText(disabledClient.name);

	await page.getByTestId('facet-status-trigger').click();
	await page.getByTestId('facet-status-option-true').click();
	await expect(page.getByRole('row', { name: disabledClient.name })).toBeVisible();
	await expect(page.getByRole('row', { name: oidcClients.nextcloud.name })).not.toBeVisible();

	await page.getByTestId('facet-status-trigger').click();
	await page.getByTestId('facet-status-option-false').click();
	await expect(page.getByRole('row', { name: oidcClients.nextcloud.name })).toBeVisible();
	await expect(page.getByRole('row', { name: disabledClient.name })).not.toBeVisible();
});

test('Filter clients by PAR requirement', async ({ page, request }) => {
	const parClient = oidcClients.parClient;

	// Enable PAR on the PAR test client
	await request.put(`/api/admin/clients/${parClient.id}`, {
		data: {
			name: parClient.name,
			callbackURLs: [parClient.callbackUrl],
			logoutCallbackURLs: [],
			isPublic: false,
			pkceEnabled: false,
			pkceSupported: false,
			requiresReauthentication: false,
			requiresPushedAuthorizationRequests: true,
			credentials: { federatedIdentities: [] },
			isGroupRestricted: false
		}
	});

	await page.goto('/settings/admin/clients');
	await expect(page.getByTestId('facet-par-trigger')).not.toBeVisible();

	await page.getByRole('button', { name: 'Columns' }).click();
	await page.getByRole('switch', { name: 'PAR' }).click();
	await page.keyboard.press('Escape');

	// Open PAR filter and select "On"
	await page.getByTestId('facet-par-trigger').click();
	await page.getByTestId('facet-par-option-true').click();

	// Only the PAR client should be visible
	await expect(page.getByRole('row', { name: parClient.name })).toBeVisible();
	await expect(page.getByRole('row', { name: oidcClients.nextcloud.name })).not.toBeVisible();

	// Reset the filter to "Any", then select "Off" to invert it
	await page.getByTestId('facet-par-trigger').click();
	await page.getByTestId('facet-par-option-any').click();
	await expect(page.getByRole('row', { name: oidcClients.nextcloud.name })).toBeVisible();
	await page.getByTestId('facet-par-trigger').click();
	await page.getByTestId('facet-par-option-false').click();

	// PAR client should be hidden, others visible
	await expect(page.getByRole('row', { name: oidcClients.nextcloud.name })).toBeVisible();
	await expect(page.getByRole('row', { name: parClient.name })).not.toBeVisible();

	// Hiding the column drops its filter
	await page.getByRole('button', { name: 'Columns' }).click();
	await page.getByRole('switch', { name: 'PAR' }).click();
	await page.keyboard.press('Escape');
	await expect(page.getByTestId('facet-par-trigger')).not.toBeVisible();
	await expect(page.getByRole('row', { name: parClient.name })).toBeVisible();
});

test('Update client allowed user groups', async ({ page }) => {
	await page.goto(`/settings/admin/clients/${oidcClients.nextcloud.id}`);
	await page.getByRole('tab', { name: 'Access', exact: true }).click();

	await page.getByRole('radio', { name: 'Selected groups' }).click();

	await page.getByRole('button', { name: 'Allow groups', exact: true }).click();
	const picker = page.getByRole('dialog');
	await picker.getByRole('checkbox', { name: userGroups.designers.friendlyName }).click();
	await picker.getByRole('checkbox', { name: userGroups.developers.friendlyName }).click();
	await picker.getByRole('button', { name: 'Allow 2 groups' }).click();
	await expect(page.locator('[data-type="success"]').last()).toHaveText('Allowed groups updated');
	await expect(page.getByRole('link', { name: userGroups.designers.friendlyName })).toBeVisible();

	await page
		.getByRole('button', { name: `Remove ${userGroups.designers.friendlyName} from` })
		.click();
	await expect(page.getByRole('link', { name: userGroups.designers.friendlyName })).toHaveCount(0);

	await page.reload();

	await expect(page.getByRole('link', { name: userGroups.designers.friendlyName })).toHaveCount(0);
	await expect(page.getByRole('link', { name: userGroups.developers.friendlyName })).toBeVisible();
});
