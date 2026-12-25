import { test as setup } from '@playwright/test';
import { authFile } from 'utils/fs.util';
import { cleanupBackend } from '../../utils/cleanup.util';

setup('authenticate', async ({ page }) => {
	await cleanupBackend();

	await page.goto('/api/test/sign-in?redirect=/settings/account');
	await page.waitForURL('/settings/account');
	await page.evaluate(() => localStorage.setItem('keep-signed-in', 'true'));

	await page.context().storageState({ path: authFile });
});
