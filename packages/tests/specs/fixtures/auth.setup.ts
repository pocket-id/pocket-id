import { test as setup } from '@playwright/test';
import { authFile } from 'utils/fs.util';
import playwrightConfig from '../../playwright.config';
import { cleanupBackend } from '../../utils/cleanup.util';

setup('authenticate', async ({ page }) => {
	await cleanupBackend();

	// The backend signs the token of the session every reset seeds, which stays valid across resets
	const sessionToken = await page.request.post('/api/test/sessiontoken').then((r) => r.text());
	await page.context().addCookies([
		{
			name: '__Host-session_token',
			value: sessionToken,
			url: playwrightConfig.use!.baseURL,
			secure: true,
			httpOnly: true,
			sameSite: 'Lax'
		}
	]);
	await page.goto('/settings/account');
	await page.waitForURL('/settings/account');
	await page.evaluate(() => localStorage.setItem('keep-signed-in', 'true'));

	await page.context().storageState({ path: authFile });
});
