import test, { expect } from '@playwright/test';
import { cleanupBackend } from '../utils/cleanup.util';

// The WireMock container that stands in for a SIEM and keeps every batch it receives
const siemURL = process.env.SIEM_URL ?? 'http://localhost:18125';

test.skip(!siemURL, 'Skipping audit log stream tests because SIEM_URL is empty');

type ShippedEvent = {
	authorization: string;
	source: string;
	eventType: string;
	metadata: Record<string, unknown>;
};

// Returns the events the SIEM received, each with the authorization header of its batch
async function shippedEvents(): Promise<ShippedEvent[]> {
	const response = await fetch(`${siemURL}/__admin/requests/find`, {
		method: 'POST',
		body: JSON.stringify({ method: 'POST', url: '/ingest' })
	});
	const { requests } = (await response.json()) as {
		requests: { headers: Record<string, string>; body: string }[];
	};

	return requests.flatMap((request) =>
		request.body
			.split('\n')
			.filter(Boolean)
			.map((line) => ({ authorization: request.headers.Authorization, ...JSON.parse(line) }))
	);
}

test.beforeEach(async () => {
	await cleanupBackend();
	await fetch(`${siemURL}/__admin/requests`, { method: 'DELETE' });
});

test('Ships audit events to the SIEM', async ({ page }) => {
	// With several replicas, the one that ships may not be the one that recorded the event, and then it waits for its next flush
	test.setTimeout(30_000);

	await page.goto('/settings/admin/user-groups');
	await page.getByRole('button', { name: 'Add group' }).click();
	await page.getByLabel('Friendly name').fill('Security operations');
	await page.getByRole('dialog').getByRole('button', { name: 'Add group' }).click();
	await expect(page.locator('[data-type="success"]')).toHaveText('Security operations added');

	await expect
		.poll(
			async () =>
				(await shippedEvents()).find(
					(e) => e.eventType === 'GROUP_CREATED' && e.metadata.groupName === 'Security operations'
				),
			{ timeout: 20_000 }
		)
		.toMatchObject({ authorization: 'Bearer e2e-siem-key', source: 'pocket-id' });
});
