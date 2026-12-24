import { chromium, devices, expect, type Page } from '@playwright/test';
import { execFile, spawn, spawnSync } from 'node:child_process';
import { once } from 'node:events';
import fs from 'node:fs';
import net, { type AddressInfo } from 'node:net';
import path from 'node:path';
import { text } from 'node:stream/consumers';
import { setTimeout as sleep } from 'node:timers/promises';
import { parseArgs, promisify } from 'node:util';
import passkeyUtil from './utils/passkey.util.ts';

const usage = `Runs an isolated Pocket ID with the data of the end-to-end tests, without Docker.
Every command first builds and starts what is missing or outdated, so there is no need to run "up" before the others.

  pnpm sandbox up                         Start it and print its URLs
  pnpm sandbox shot <path>...             Take a screenshot of each path and report errors of the page
  pnpm sandbox run < script.js            Run Playwright code with page, context, shot(name), addPasskey(user) and expect
  pnpm sandbox test [playwright args]     Run the end-to-end tests that need no other containers, e.g. "test user-group -g create"
  pnpm sandbox reset [--empty] [KEY=value]...   Start over with fresh data and these environment variables, --empty leaves out the test data
  pnpm sandbox down                       Stop it and delete its data

Options of shot and run:
  --user <name>    Sign in as tim (admin, the default), craig, eddy or none
  --phone          Use the viewport of a phone
  --dark           Use the dark theme
  --full           Capture the whole page instead of the viewport
  --locale <tag>   Use another language, e.g. de

Set SANDBOX=<name> to use a separate one, e.g. when several agents work in the same checkout.`;

interface State {
	backendPid: number;
	frontendPid: number;
	backendPort: number;
	clusterPort: number;
	frontendPort: number;
	binaryBuiltAt: number;
	seeded: boolean;
	env: Record<string, string>;
}

const repoDir = path.resolve(import.meta.dirname, '../..');
const sandboxName = process.env.SANDBOX ?? 'default';
const sandboxDir = path.join(repoDir, '.tmp/sandbox', sandboxName);
const stateFile = path.join(sandboxDir, 'state.json');
const binary = path.join(sandboxDir, 'pocket-id');

function readState(): State | undefined {
	return fs.existsSync(stateFile) ? JSON.parse(fs.readFileSync(stateFile, 'utf8')) : undefined;
}

// Saved as soon as a process starts, so it can be stopped even if a later step fails
function saveState(state: State) {
	fs.writeFileSync(stateFile, JSON.stringify(state, null, '\t'));
}

// Reports whether the process still is the one that was started, since its ID can belong to another program after a reboot
function isRunning(pid: number, commandPart: string) {
	const { stdout } = spawnSync('ps', ['-o', 'command=', '-p', String(pid)], { encoding: 'utf8' });
	return stdout.includes(commandPart);
}

const backendRuns = (state: State) => isRunning(state.backendPid, binary);
const frontendRuns = (state: State) =>
	isRunning(state.frontendPid, `--port ${state.frontendPort} `);

// Starts a process that outlives this command and leads its own process group, so its children can be stopped with it
function startProcess(
	command: string,
	args: string[],
	cwd: string,
	env: NodeJS.ProcessEnv,
	logName: string
) {
	const log = fs.openSync(path.join(sandboxDir, logName), 'w');
	const child = spawn(command, args, { cwd, env, detached: true, stdio: ['ignore', log, log] });
	child.unref();
	return child.pid!;
}

async function stopProcess(pid: number, stillRuns: () => boolean) {
	if (!stillRuns()) return;
	process.kill(-pid, 'SIGTERM');
	for (let i = 0; i < 50 && stillRuns(); i++) await sleep(100);
	if (stillRuns()) process.kill(-pid, 'SIGKILL');
}

async function waitUntilReady(url: string, stillRuns: () => boolean, logName: string) {
	const deadline = Date.now() + 60_000;
	while (Date.now() < deadline && stillRuns()) {
		const response = await fetch(url).catch(() => undefined);
		if (response?.ok) return;
		await sleep(100);
	}
	const log = fs.readFileSync(path.join(sandboxDir, logName), 'utf8');
	throw new Error(
		`${url} did not become ready, try "pnpm sandbox reset" if a migration changed:\n${log.slice(-3000)}`
	);
}

async function freePort() {
	const server = net.createServer().listen(0, '127.0.0.1');
	await once(server, 'listening');
	const { port } = server.address() as AddressInfo;
	server.close();
	return port;
}

// Keeps commands that run at the same time from starting the sandbox twice
async function withLock<T>(action: () => Promise<T>): Promise<T> {
	const lockFile = path.join(repoDir, '.tmp/sandbox', `${sandboxName}.lock`);
	fs.mkdirSync(path.dirname(lockFile), { recursive: true });
	for (;;) {
		try {
			fs.writeFileSync(lockFile, String(process.pid), { flag: 'wx' });
			break;
		} catch {
			// A command that was killed leaves its lock behind
			const owner = fs.existsSync(lockFile) ? Number(fs.readFileSync(lockFile, 'utf8')) : 0;
			if (owner && !isRunning(owner, 'sandbox')) fs.rmSync(lockFile, { force: true });
			await sleep(100);
		}
	}
	try {
		return await action();
	} finally {
		fs.rmSync(lockFile, { force: true });
	}
}

async function startBackend(state: State) {
	state.backendPid = startProcess(
		binary,
		[],
		sandboxDir,
		{
			// The environment of the shell is left out, because it could point to the database of another instance
			PATH: process.env.PATH,
			HOME: process.env.HOME,
			APP_ENV: 'test',
			APP_URL: `http://localhost:${state.frontendPort}`,
			HOST: '127.0.0.1',
			PORT: String(state.backendPort),
			CLUSTER_ADDRESS: '127.0.0.1',
			CLUSTER_PORT: String(state.clusterPort),
			// The signing key of the test data is encrypted with this key
			ENCRYPTION_KEY: 'test-encryption-key',
			ANALYTICS_DISABLED: 'true',
			VERSION_CHECK_DISABLED: 'true',
			// The FIDO Alliance only allows about one download per hour and IP address
			FIDO_MDS_URL: 'disabled',
			FIDO_CMDS_URL: 'disabled',
			E2E_TEST_HOST: 'localhost',
			...state.env
		},
		'backend.log'
	);
	saveState(state);
	await waitUntilReady(
		`http://127.0.0.1:${state.backendPort}/healthz`,
		() => backendRuns(state),
		'backend.log'
	);
}

async function updateBackend(state: State, startOver?: { env: State['env']; empty: boolean }) {
	// Go only writes the binary again if the code changed
	await promisify(execFile)(
		'go',
		['build', '-tags', 'e2etest,exclude_frontend', '-o', binary, './cmd'],
		{ cwd: path.join(repoDir, 'backend') }
	);
	const binaryBuiltAt = fs.statSync(binary).mtimeMs;
	if (!startOver && state.binaryBuiltAt === binaryBuiltAt && backendRuns(state)) return;

	// Fresh data needs a restart too, because emptying the tables wouldn't apply a migration that was edited
	await stopProcess(state.backendPid, () => backendRuns(state));
	state.binaryBuiltAt = binaryBuiltAt;
	if (startOver) {
		fs.rmSync(path.join(sandboxDir, 'data'), { recursive: true, force: true });
		state.env = startOver.env;
		state.seeded = false;
	}
	await startBackend(state);

	if (startOver && !startOver.empty) {
		const url = `http://127.0.0.1:${state.backendPort}/api/test/reset?skip-ldap=true`;
		const response = await fetch(url, { method: 'POST' });
		if (!response.ok) throw new Error(`Failed to seed the data, see ${sandboxDir}/backend.log`);
	}
	state.seeded = true;
}

async function startFrontend(state: State) {
	state.frontendPid = startProcess(
		'pnpm',
		['exec', 'vp', 'dev', '--port', String(state.frontendPort), '--strictPort'],
		path.join(repoDir, 'frontend'),
		{
			...process.env,
			DEVELOPMENT_BACKEND_URL: `http://127.0.0.1:${state.backendPort}`,
			// Vite refuses a second dev server with the same cache, such as the one a developer has open
			VITE_CACHE_DIR: `node_modules/.vite-sandbox-${sandboxName}`
		},
		'frontend.log'
	);
	saveState(state);
	await waitUntilReady(appURL(state), () => frontendRuns(state), 'frontend.log');
}

async function up(startOver?: { env: State['env']; empty: boolean }): Promise<State> {
	return withLock(async () => {
		fs.mkdirSync(sandboxDir, { recursive: true });
		const state = readState() ?? {
			backendPid: 0,
			frontendPid: 0,
			backendPort: await freePort(),
			clusterPort: await freePort(),
			frontendPort: await freePort(),
			binaryBuiltAt: 0,
			seeded: false,
			env: {}
		};
		if (!state.seeded) startOver ??= { env: state.env, empty: false };

		// Wait for both even if one fails, so the lock isn't released while the other still starts
		const results = await Promise.allSettled([
			updateBackend(state, startOver),
			frontendRuns(state) ? undefined : startFrontend(state)
		]);
		saveState(state);
		const failure = results.find((result) => result.status === 'rejected');
		if (failure) throw failure.reason;
		return state;
	});
}

async function down() {
	await withLock(async () => {
		const state = readState();
		if (state) {
			await stopProcess(state.frontendPid, () => frontendRuns(state));
			await stopProcess(state.backendPid, () => backendRuns(state));
		}
		fs.rmSync(sandboxDir, { recursive: true, force: true });
	});
}

const appURL = (state: State) => `http://localhost:${state.frontendPort}`;

interface BrowserOptions {
	user: string;
	phone: boolean;
	dark: boolean;
	full: boolean;
	locale?: string;
}

// Opens a browser for the action and prints what went wrong on the page, which a screenshot often doesn't show
async function withBrowser(
	state: State,
	options: BrowserOptions,
	action: (page: Page, shot: (name: string) => Promise<void>) => Promise<void>
) {
	const browser = await chromium.launch();
	const context = await browser.newContext({
		...(options.phone ? devices['iPhone 15'] : { viewport: { width: 1280, height: 800 } }),
		baseURL: appURL(state),
		colorScheme: options.dark ? 'dark' : 'light',
		locale: options.locale ?? 'en-US'
	});
	context.setDefaultTimeout(10_000);
	const page = await context.newPage();

	const problems = new Set<string>();
	page.on('pageerror', (error) => problems.add(`Uncaught ${error.stack ?? error.message}`));
	page.on('console', (message) => {
		// Failed requests are reported with their URL below
		if (message.type() === 'error' && !message.text().startsWith('Failed to load resource')) {
			problems.add(`Console: ${message.text()}`);
		}
	});
	page.on('response', (response) => {
		// The app asks for logos that may not exist and shows a fallback
		const request = response.request();
		if (response.status() >= 400 && request.resourceType() !== 'image') {
			problems.add(`${response.status()} ${request.method()} ${response.url()}`);
		}
	});

	const variant = [
		options.user !== 'tim' && options.user,
		options.phone && 'phone',
		options.dark && 'dark',
		options.locale
	];
	const shot = async (name: string) => {
		// Requests that never end, such as long polls, must not fail the screenshot
		await page.waitForLoadState('networkidle', { timeout: 5000 }).catch(() => {});
		const file = path.join(
			sandboxDir,
			'shots',
			`${[name, ...variant].filter(Boolean).join('.')}.png`
		);
		await page.screenshot({
			path: file,
			fullPage: options.full,
			animations: 'disabled',
			scale: 'css'
		});
		console.log(`${file} (${page.url()})`);
	};

	try {
		if (options.user !== 'none') {
			await context.request.get(`/api/test/sign-in?user=${options.user}`, { maxRedirects: 0 });
			if (options.user in passkeyUtil.passkeys) {
				await (
					await passkeyUtil.init(page)
				).addPasskey(options.user as keyof typeof passkeyUtil.passkeys);
			}
		}
		await action(page, shot);
	} catch (error) {
		await shot('failure');
		throw error;
	} finally {
		if (problems.size > 0) console.log(`\nProblems on the page:\n${[...problems].join('\n')}`);
		await browser.close();
	}
}

async function main() {
	const [command, ...args] = process.argv.slice(2);

	// Everything after "test" belongs to Playwright
	if (command === 'test') {
		const state = await up();
		// Pages load slower from the dev server than from a build, and its proxy occasionally stalls a request, which a retry tells apart from a real failure
		const { status } = spawnSync(
			'pnpm',
			[
				'exec',
				'playwright',
				'test',
				'--project=browser-chrome',
				'--reporter=dot',
				'--timeout=30000',
				'--retries=1',
				...args
			],
			{
				cwd: import.meta.dirname,
				stdio: 'inherit',
				env: {
					...process.env,
					APP_URL: appURL(state),
					E2E_SHARD: `sandbox-${sandboxName}`,
					E2E_TEST_HOST: 'localhost',
					SKIP_LDAP_TESTS: 'true',
					SCIM_SERVICE_PROVIDER_URL: '',
					SIEM_URL: ''
				}
			}
		);
		process.exitCode = status ?? 1;
		return;
	}

	const { values, positionals } = parseArgs({
		args,
		allowPositionals: true,
		options: {
			user: { type: 'string', default: 'tim' },
			phone: { type: 'boolean', default: false },
			dark: { type: 'boolean', default: false },
			full: { type: 'boolean', default: false },
			locale: { type: 'string' },
			empty: { type: 'boolean', default: false }
		}
	});

	switch (command) {
		case 'up':
		case 'reset': {
			const env = Object.fromEntries(positionals.map((pair) => pair.split(/=(.*)/s, 2)));
			const state = await up(command === 'reset' ? { env, empty: values.empty } : undefined);
			console.log(`App      ${appURL(state)}
Sign in  ${appURL(state)}/api/test/sign-in?user=tim&redirect=/settings/account
Backend  http://127.0.0.1:${state.backendPort}
Files    ${sandboxDir} (backend.log, frontend.log, data)`);
			break;
		}
		case 'shot':
			await withBrowser(await up(), values, async (page, shot) => {
				for (const target of positionals) {
					await page.goto(target);
					await shot(target.replace(/[^\w-]+/g, '-').replace(/^-|-$/g, '') || 'index');
				}
			});
			break;
		case 'run': {
			const code = await text(process.stdin);
			const AsyncFunction = (async () => {}).constructor as FunctionConstructor;
			const script = AsyncFunction('page', 'context', 'shot', 'addPasskey', 'expect', code);
			await withBrowser(await up(), values, async (page, shot) => {
				const addPasskey = async (user: keyof typeof passkeyUtil.passkeys) =>
					(await passkeyUtil.init(page)).addPasskey(user);
				await script(page, page.context(), shot, addPasskey, expect);
			});
			break;
		}
		case 'down':
			await down();
			break;
		default:
			console.log(usage);
	}
}

try {
	await main();
} catch (error) {
	console.error(error instanceof Error ? error.message : error);
	process.exitCode = 1;
}
