import {
	chromium,
	request,
	type APIRequestContext,
	type Browser,
	type Page
} from '@playwright/test';
import { spawn } from 'node:child_process';
import { once } from 'node:events';
import fs from 'node:fs';
import path from 'node:path';
import { setTimeout as sleep } from 'node:timers/promises';
import playwrightConfig from './playwright.config.ts';
import passkeyUtil from './utils/passkey.util.ts';

// Runs the official conformance suite of the OpenID Foundation against Pocket ID
// The suite's own runner executes the plans and judges the results, and this script does what the suite otherwise asks a person to do in a browser

// The release of the suite, also used for its runner
const suiteVersion = 'release-v5.3.6';
const suiteURL = 'https://localhost:8443';
// Differs from the end-to-end tests, so both can run at the same time
const appPort = '1521';
const appURL = `https://localhost:${appPort}`;

const staticClient = '[server_metadata=discovery][client_registration=static_client]';
const logoutClient = '[client_registration=static_client][response_type=code]';
// The keys are the aliases that separate the callback URLs of the plans, which lets the runner execute them in parallel
const plans = {
	basic: `oidcc-basic-certification-test-plan${staticClient}`,
	config: 'oidcc-config-certification-test-plan',
	'form-post': `oidcc-formpost-basic-certification-test-plan${staticClient}`,
	'rp-initiated-logout': `oidcc-rp-initiated-logout-certification-test-plan${logoutClient}`,
	'back-channel-logout': `oidcc-backchannel-rp-initiated-logout-certification-test-plan${logoutClient}`
};

// The heading or button of the page that proves what a screenshot is asked for, by the name of the suite's condition
// The suite accepts any image because a person usually reviews them, so only these pages are ever uploaded
const screenshotPages: Record<string, RegExp> = {
	ExpectRedirectUriErrorPage: /^Sign-in failed$/,
	ExpectSecondLoginPage: /^(Sign in|Continue) with passkey$/,
	ExpectSuccessfulLogoutPage: /^Signed out$/,
	// Instead of showing an error, Pocket ID may ask whether to sign out, which the suite allows too
	ExpectInvalidIdTokenHintErrorPage: /^Sign out$/,
	ExpectIdTokenHintRequiredErrorPage: /^Sign out$/,
	ExpectPostLogoutRedirectUriNotRegisteredErrorPage: /^Sign out$/
};

const outputDir = path.resolve(import.meta.dirname, '../../.tmp/conformance');

async function compose(args: string[], output: 'inherit' | number = 'inherit') {
	const files = ['docker-compose.yml', 'docker-compose-conformance.yml'];
	const child = spawn('docker', ['compose', ...files.flatMap((file) => ['-f', file]), ...args], {
		cwd: path.join(import.meta.dirname, 'setup'),
		stdio: ['ignore', output, output],
		env: {
			FILE_BACKEND: 'filesystem',
			...process.env,
			COMPOSE_PROJECT_NAME: 'pocket-id-conformance',
			APP_PORT: appPort,
			CONFORMANCE_SUITE_VERSION: suiteVersion
		}
	});
	const [exitCode] = await once(child, 'exit');
	return exitCode as number;
}

async function requireOk(response: { ok(): boolean; url(): string; text(): Promise<string> }) {
	if (!response.ok()) throw new Error(`${response.url()} failed: ${await response.text()}`);
}

async function createClient(app: APIRequestContext, alias: string, name: string) {
	const callbackBaseURL = `https://localhost.emobix.co.uk:8443/test/a/${alias}`;
	const response = await app.post('/api/admin/clients', {
		data: {
			name,
			callbackURLs: [`${callbackBaseURL}/callback`],
			logoutCallbackURLs: [`${callbackBaseURL}/post_logout_redirect`],
			// The other plans don't expect this request
			backchannelLogoutURL:
				alias === 'back-channel-logout' ? `${callbackBaseURL}/backchannel_logout` : ''
		}
	});
	await requireOk(response);
	const client = await response.json();
	return { client_id: client.id, client_secret: client.createdSecret.secret };
}

async function writePlanConfigs() {
	const app = await request.newContext({ baseURL: appURL });
	await requireOk(await app.post('/api/test/reset?skip-ldap=true'));
	await app.get('/api/test/sign-in', { maxRedirects: 0 });

	for (const alias of Object.keys(plans)) {
		const client = await createClient(app, alias, `Conformance ${alias}`);
		const config = {
			alias,
			description: `Pocket ID ${alias}`,
			server: { discoveryUrl: `${appURL}/.well-known/openid-configuration` },
			client,
			// Pocket ID accepts both ways to send the secret from the same client
			client_secret_post: client,
			// The refresh token test tries the token of one client with another
			client2: await createClient(app, alias, `Conformance ${alias} 2`)
		};
		fs.writeFileSync(path.join(outputDir, `${alias}.json`), JSON.stringify(config));
	}
	await app.dispose();
}

// Follows the pages of Pocket ID like a user who agrees to everything, until the browser is back at the suite or Pocket ID has nothing left to do
async function followPages(page: Page, onPage: (name: string) => Promise<void>) {
	const action = page.getByRole('button', {
		name: /^(Sign in with passkey|Continue with passkey|Continue to .+|Sign out)$/,
		// The buttons are disabled while they load
		disabled: false
	});
	const callback = page.getByRole('heading', { name: 'Response received' });
	const end = page.getByRole('heading', { name: /^(Sign-in failed|Signed out)$/ });

	for (;;) {
		await action.or(end).or(callback).waitFor();
		if (await callback.isVisible()) return;
		if (await end.isVisible()) return onPage(await end.innerText());
		await onPage(await action.innerText());
		await action.click();
	}
}

async function visit(
	page: Page,
	suite: APIRequestContext,
	moduleId: string,
	{ url, method }: { url: string; method: string }
) {
	// The placeholder is the log entry that waits for a screenshot
	const log: { src: string; upload?: string }[] = await (
		await suite.get(`/api/log/${moduleId}`)
	).json();
	const placeholder = log.find((entry) => entry.upload);

	if (method === 'POST') {
		const target = new URL(url);
		const fields = [...target.searchParams];
		target.search = '';
		await page.evaluate(
			({ action, fields }) => {
				const doc = (globalThis as any).document;
				const form = Object.assign(doc.createElement('form'), { method: 'POST', action });
				for (const [name, value] of fields) {
					form.append(Object.assign(doc.createElement('input'), { type: 'hidden', name, value }));
				}
				doc.body.append(form);
				form.submit();
			},
			{ action: target.href, fields }
		);
	} else {
		await page.goto(url);
	}

	let screenshot: Buffer | undefined;
	await followPages(page, async (name) => {
		if (placeholder && screenshotPages[placeholder.src]?.test(name)) {
			// The suite accepts at most 500 KB
			screenshot = await page.screenshot({ type: 'jpeg', quality: 80, animations: 'disabled' });
		}
	});
	// The suite may finish the module as soon as it has the screenshot, so the sign-in has to be complete by then
	if (screenshot) {
		await requireOk(
			await suite.post(`/api/log/${moduleId}/images/${placeholder!.upload}`, {
				headers: { 'Content-Type': 'text/plain' },
				data: `data:image/jpeg;base64,${screenshot.toString('base64')}`
			})
		);
	}
}

// Visits the URLs a test module asks for until the module is done
async function playUser(browser: Browser, suite: APIRequestContext, moduleId: string) {
	// Every module starts signed out, and staying signed in is a choice the browser remembers
	const context = await browser.newContext({
		locale: 'en-US',
		storageState: {
			cookies: [],
			origins: [{ origin: appURL, localStorage: [{ name: 'keep-signed-in', value: 'true' }] }]
		}
	});
	context.setDefaultTimeout(15_000);
	const page = await context.newPage();
	try {
		await (await passkeyUtil.init(page)).addPasskey('tim');
		let lastVisit = Date.now();
		for (;;) {
			const { status } = await (await suite.get(`/api/info/${moduleId}`)).json();
			if (status === 'FINISHED' || status === 'INTERRUPTED') return;

			const { browser: requests } = await (await suite.get(`/api/runner/${moduleId}`)).json();
			const next = requests.urlsWithMethod[0];
			if (!next) {
				// The longest pause of a test is 30 seconds, so a module that waits longer misses a screenshot
				if (Date.now() - lastVisit > 60_000)
					throw new Error('The page the module asked a screenshot of never came');
				await sleep(200);
				continue;
			}
			await suite.post(`/api/runner/browser/${moduleId}/visit`, { params: { url: next.url } });
			await visit(page, suite, moduleId, next);
			lastVisit = Date.now();
		}
	} catch (error) {
		await page.screenshot({ path: path.join(outputDir, `stuck-${moduleId}.png`) }).catch(() => {});
		// The module would otherwise wait for its timeout
		await suite.delete(`/api/runner/${moduleId}`);
		throw new Error(`Module ${moduleId} got stuck at ${page.url()}`, { cause: error });
	} finally {
		await context.close();
	}
}

async function saveReports(suite: APIRequestContext) {
	const { data } = await (await suite.get('/api/plan?length=100')).json();
	for (const plan of data) {
		const report = await suite.get(`/api/plan/exporthtml/${plan._id}`);
		await requireOk(report);
		fs.writeFileSync(path.join(outputDir, `${plan.config.alias}.zip`), await report.body());
	}
}

async function main() {
	fs.rmSync(outputDir, { recursive: true, force: true });
	fs.mkdirSync(outputDir, { recursive: true });

	// A run that was aborted leaves its containers behind
	await compose(['down', '-v']);
	const upExitCode = await compose(['up', '-d', '--build', '--wait', 'pocket-id', 'nginx']);
	if (upExitCode !== 0) return upExitCode;
	await writePlanConfigs();

	let runnerExitCode: number | undefined;
	const runner = compose([
		'run',
		'--build',
		// A rebuilt image would replace the Pocket ID container whose network the suite shares
		'--no-deps',
		'--rm',
		'runner',
		'--verbose',
		'--expected-failures-file=/expected/expected-failures.json',
		'--expected-skips-file=/expected/expected-skips.json',
		...process.argv.slice(2),
		...Object.entries(plans).flatMap(([alias, plan]) => [plan, `${alias}.json`])
	]).then((exitCode) => (runnerExitCode = exitCode));

	const suite = await request.newContext({ baseURL: suiteURL });
	const browser = await chromium.launch(playwrightConfig.use!.launchOptions);
	const modules = new Map<string, Promise<void>>();
	const errors: unknown[] = [];
	while (runnerExitCode === undefined) {
		const moduleIds: string[] = await (await suite.get('/api/runner/running')).json();
		for (const moduleId of moduleIds) {
			if (modules.has(moduleId)) continue;
			modules.set(
				moduleId,
				playUser(browser, suite, moduleId).catch((error) => void errors.push(error))
			);
		}
		await sleep(200);
	}
	await Promise.all([runner, ...modules.values()]);
	await browser.close();
	await saveReports(suite);

	for (const error of errors) console.error(error);
	console.log(`Reports: ${outputDir}`);
	return errors.length > 0 ? 1 : runnerExitCode;
}

try {
	process.exitCode = await main();
} finally {
	const log = fs.openSync(path.join(outputDir, 'containers.log'), 'w');
	await compose(['logs', '--no-color', 'pocket-id', 'server'], log);
	await compose(['down', '-v']);
}
