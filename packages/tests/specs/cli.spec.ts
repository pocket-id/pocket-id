import { expect, test } from '@playwright/test';
import AdmZip from 'adm-zip';
import { execFileSync, ExecFileSyncOptions } from 'child_process';
import crypto from 'crypto';
import fs from 'fs';
import path from 'path';
import { cleanupBackend } from 'utils/cleanup.util';
import { pathFromRoot, tmpDir } from 'utils/fs.util';

const containerName = 'pocket-id';
const setupDir = pathFromRoot('setup');
const exampleExportPath = pathFromRoot('resources/export');
const dockerCommandMaxBuffer = 100 * 1024 * 1024;
let mode: 'sqlite' | 'postgres' | 's3' | 'francis' = 'sqlite';

// Set when the tests run against the Helm chart in the cluster that setup/kubernetes/up.sh creates, where the commands run with kubectl instead of Docker Compose
const kubernetesNamespace = process.env.E2E_KUBERNETES_NAMESPACE;
const kubeconfig = pathFromRoot('setup/kubernetes/.kubeconfig');
const cliPodName = 'pocket-id-cli';

// With a standalone Francis runtime the actor data lives in the runtime's own store rather than in Pocket ID's database, so an export cannot include francis.bin and an import refuses an archive that carries one.
function isRemoteFrancis(): boolean {
	return mode === 'francis';
}

test.beforeAll(() => {
	if (kubernetesNamespace) {
		return;
	}
	const dockerComposeLs = runDockerCommand(['compose', 'ls', '--format', 'json']);
	if (dockerComposeLs.includes('francis')) {
		mode = 'francis';
	} else if (dockerComposeLs.includes('postgres')) {
		mode = 'postgres';
	} else if (dockerComposeLs.includes('s3')) {
		mode = 's3';
	}
	console.log(`Running CLI tests in ${mode.toUpperCase()} mode`);
});

test('Export', async () => {
	// Reset the backend but with LDAP setup because the example export has no LDAP data
	await cleanupBackend({ skipLdapSetup: true });

	// Export the data from the seeded container
	const exportPath = path.join(tmpDir, 'export.zip');
	const extractPath = path.join(tmpDir, 'export-extracted');

	runExport(exportPath);
	unzipExport(exportPath, extractPath);

	compareExports(exampleExportPath, extractPath);
});

test('Export via stdout', async () => {
	await cleanupBackend({ skipLdapSetup: true });

	const stdoutBuffer = runExportToStdout();
	const stdoutExtractPath = path.join(tmpDir, 'export-stdout-extracted');
	unzipExportBuffer(stdoutBuffer, stdoutExtractPath);

	compareExports(exampleExportPath, stdoutExtractPath);
});

test('Import SQLite export', async () => {
	// Reset the backend without seeding
	await cleanupBackend({ skipSeed: true });

	// Run the import with the example export data
	const exampleExportArchivePath = path.join(tmpDir, 'example-export.zip');
	archiveExampleExport(exampleExportArchivePath);

	try {
		stopApp();
		runImport(exampleExportArchivePath);
	} finally {
		startApp();
	}

	// Export again from the imported instance
	const exportPath = path.join(tmpDir, 'export.zip');
	const exportExtracted = path.join(tmpDir, 'export-extracted');
	runExport(exportPath);
	unzipExport(exportPath, exportExtracted);

	compareExports(exampleExportPath, exportExtracted);
});

test('Import SQLite export via stdin', async () => {
	await cleanupBackend({ skipSeed: true });

	const exampleExportArchivePath = path.join(tmpDir, 'example-export-stdin.zip');
	const exampleExportBuffer = archiveExampleExport(exampleExportArchivePath);

	try {
		stopApp();
		runImportFromStdin(exampleExportBuffer);
	} finally {
		startApp();
	}

	const exportPath = path.join(tmpDir, 'export-from-stdin.zip');
	const exportExtracted = path.join(tmpDir, 'export-from-stdin-extracted');
	runExport(exportPath);
	unzipExport(exportPath, exportExtracted);

	compareExports(exampleExportPath, exportExtracted);
});

test('Import rejects an archive with actor data against a standalone runtime', async () => {
	test.skip(
		!isRemoteFrancis(),
		'Only applies when a standalone Francis runtime owns the actor data'
	);

	// Keeping francis.bin makes this the archive of a deployment that embedded the runtime, which has nowhere to be restored here
	const archivePath = path.join(tmpDir, 'example-export-with-actors.zip');
	const archive = archiveExampleExport(archivePath, true);

	// The import aborts before it opens the database, so the running instance is left untouched
	let stderr = '';
	expect(() => {
		try {
			runImportFromStdin(archive);
		} catch (err: any) {
			stderr = err?.stderr?.toString() ?? '';
			throw err;
		}
	}).toThrow();

	expect(stderr).toContain('francis.bin');
});

function compareExports(dir1: string, dir2: string): void {
	const hashes1 = hashAllFiles(dir1);
	const hashes2 = hashAllFiles(dir2);

	const files1 = Object.keys(hashes1).sort();
	const files2 = Object.keys(hashes2).sort();
	expect(files2).toEqual(files1);

	for (const file of files1) {
		expect(hashes2[file], `${file} hash should match`).toEqual(hashes1[file]);
	}

	// Compare database.json contents
	const expectedData = loadJSON(path.join(dir1, 'database.json'));
	const actualData = loadJSON(path.join(dir2, 'database.json'));

	// The built-in API's audience follows the APP_URL of the stack that produced the export
	for (const api of expectedData.tables.apis) {
		api.audience = api.audience.replace('http://localhost:1411', test.info().project.use.baseURL!);
	}

	// The newest version that started is the one of the image that started on the imported data, and the reset marker names the reset before the export
	// The audit log stream cursor belongs to the stack's own stream, which the import skips and the reset keeps
	actualData.tables.kv = actualData.tables.kv.filter(
		(row: { key: string }) =>
			!['newest_version', 'e2e_reset', 'audit_log_stream_cursor'].includes(row.key)
	);

	// Check special fields
	validateSpecialFields(actualData);

	// Normalize and compare
	const normalizedExpected = normalizeJSON(expectedData);
	const normalizedActual = normalizeJSON(actualData);
	expect(normalizedActual).toEqual(normalizedExpected);

	// Compare francis.bin contents
	// The reference export always carries it, while the produced one only does when Pocket ID owns the actor data
	const file1 = path.join(dir1, 'francis.bin');
	const file2 = path.join(dir2, 'francis.bin');

	if (isRemoteFrancis()) {
		expect(
			fs.existsSync(file2),
			`${file2} must not exist: the standalone Francis runtime owns the actor data`
		).toBe(false);
		return;
	}

	for (const filePath of [file1, file2]) {
		expect(fs.existsSync(filePath), `${filePath} should exist`).toBe(true);

		const header = fs.readFileSync(filePath).subarray(0, 64).toString('latin1');
		expect(header).toContain('francis-backup');

		const fileSize = fs.statSync(filePath).size;
		expect(fileSize).toBeGreaterThan(1000);
	}
}

// archiveExampleExport zips the reference export so it can be fed back to the import command
// With a standalone Francis runtime it drops francis.bin, so the archive matches what an export produces in that topology
// keepActorsBackup overrides that to build the archive the import is expected to reject
function archiveExampleExport(outputPath: string, keepActorsBackup = false): Buffer {
	fs.rmSync(outputPath, { force: true });

	const skipActorsBackup = isRemoteFrancis() && !keepActorsBackup;

	// Add the files one by one because adm-zip's addLocalFolder skips symlinks that leave the folder, like the one to the bundled application assets
	const zip = new AdmZip();
	const addFolder = (localPath: string, zipPath: string) => {
		for (const file of fs.readdirSync(localPath)) {
			const filePath = path.join(localPath, file);
			if (fs.statSync(filePath).isDirectory()) {
				addFolder(filePath, path.posix.join(zipPath, file));
			} else if (!(skipActorsBackup && zipPath === '' && file === 'francis.bin')) {
				zip.addLocalFile(filePath, zipPath);
			}
		}
	};
	addFolder(exampleExportPath, '');

	const buffer = zip.toBuffer();
	fs.writeFileSync(outputPath, buffer);
	return buffer;
}

// Helper to load JSON files
function loadJSON(path: string) {
	return JSON.parse(fs.readFileSync(path, 'utf-8'));
}

function normalizeJSON(obj: any): any {
	if (typeof obj === 'string') {
		try {
			// Normalize JSON strings
			const parsed = JSON.parse(atob(obj));
			return JSON.stringify(normalizeJSON(parsed));
		} catch {
			return obj;
		}
	}

	if (Array.isArray(obj)) {
		// Sort arrays to make order irrelevant
		return obj
			.map(normalizeJSON)
			.sort((a, b) => JSON.stringify(a).localeCompare(JSON.stringify(b)));
	} else if (obj && typeof obj === 'object') {
		const ignoredKeys = ['id', 'created_at', 'expires_at', 'credentials', 'provider', 'version'];

		// Sort and normalize object keys, skipping ignored ones
		return Object.keys(obj)
			.filter((key) => !ignoredKeys.includes(key))
			.sort()
			.reduce(
				(acc, key) => {
					acc[key] = normalizeJSON(obj[key]);
					return acc;
				},
				{} as Record<string, any>
			);
	}

	return obj;
}

function validateSpecialFields(obj: any): void {
	if (Array.isArray(obj)) {
		for (const item of obj) validateSpecialFields(item);
	} else if (obj && typeof obj === 'object') {
		for (const [key, value] of Object.entries(obj)) {
			if (key === 'id') {
				expect(isUUID(value), `Expected '${value}' to be a valid UUID`).toBe(true);
			} else if (key === 'created_at' || key === 'expires_at') {
				expect(
					isValidISODate(value),
					`Expected '${key}' = ${value} to be a valid ISO 8601 date string`
				).toBe(true);
			} else if (key === 'provider') {
				expect(
					['postgres', 'sqlite'].includes(value as string),
					`Expected 'provider' to be either 'postgres' or 'sqlite', got '${value}'`
				).toBe(true);
			} else if (key === 'version') {
				expect(value).toBeGreaterThanOrEqual(20261114130000);
			} else {
				validateSpecialFields(value);
			}
		}
	}
}

function isUUID(value: any): boolean {
	if (typeof value !== 'string') return false;
	const uuidRegex = /^[^-]{8}-[^-]{4}-[^-]{4}-[^-]{4}-[^-]{12}$/;
	return uuidRegex.test(value);
}

function isValidISODate(value: any): boolean {
	const isoRegex = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?Z$/;
	if (!isoRegex.test(value)) return false;
	const date = new Date(value);
	return !isNaN(date.getTime());
}

// An import needs Pocket ID stopped, which in the cluster means no replica left
function stopApp(): void {
	if (!kubernetesNamespace) {
		runDockerComposeCommand(['stop', containerName]);
		return;
	}
	runKubectl(['scale', 'deployment', containerName, '--replicas=0']);
	runKubectl([
		'wait',
		'--for=delete',
		'pod',
		'-l',
		'app.kubernetes.io/name=pocket-id',
		'--timeout=60s'
	]);
}

function startApp(): void {
	if (!kubernetesNamespace) {
		runDockerComposeCommand(['up', '-d', containerName]);
		return;
	}
	runKubectl(['scale', 'deployment', containerName, '--replicas=2']);
	runKubectl(['rollout', 'status', 'deployment', containerName, '--timeout=120s']);
}

// Runs a Pocket ID command in a pod of its own that has the configuration of the deployment, which works while no replica runs
function runInCliPod(command: string[], input: Buffer): void {
	const deployment = JSON.parse(
		runKubectl(['get', 'deployment', containerName, '-o', 'json']).toString()
	);
	const spec = deployment.spec.template.spec;
	const { livenessProbe, readinessProbe, ...container } = spec.containers[0];
	const overrides = {
		spec: {
			...spec,
			restartPolicy: 'Never',
			containers: [{ ...container, name: cliPodName, command, stdin: true, stdinOnce: true }]
		}
	};
	runKubectl(
		[
			'run',
			cliPodName,
			'--rm',
			'-i',
			'--quiet',
			'--restart=Never',
			`--image=${container.image}`,
			`--overrides=${JSON.stringify(overrides)}`
		],
		{ input }
	);
}

function runKubectl(args: string[], options?: ExecFileSyncOptions): Buffer {
	return execFileSync(
		'kubectl',
		['--kubeconfig', kubeconfig, '-n', kubernetesNamespace!, ...args],
		{
			stdio: 'pipe',
			maxBuffer: dockerCommandMaxBuffer,
			...options
		}
	) as Buffer;
}

function runImport(pathToFile: string) {
	// The cluster can't mount a file of the host, so the archive goes through stdin there
	if (kubernetesNamespace) {
		runImportFromStdin(fs.readFileSync(pathToFile));
		return;
	}
	const importContainerId = runDockerComposeCommand([
		'run',
		'-d',
		'-v',
		`${pathToFile}:/app/data/pocket-id-export.zip`,
		containerName,
		'/app/pocket-id',
		'import',
		'--path',
		'/app/data/pocket-id-export.zip',
		'--yes'
	]);
	try {
		runDockerCommand(['wait', importContainerId]);
	} finally {
		runDockerCommand(['rm', '-f', importContainerId]);
	}
}

function runImportFromStdin(archive: Buffer): void {
	if (kubernetesNamespace) {
		runInCliPod(['/app/pocket-id', 'import', '--yes', '--path', '-'], archive);
		return;
	}
	runDockerComposeCommandRaw(
		['run', '--rm', '-T', containerName, '/app/pocket-id', 'import', '--yes', '--path', '-'],
		{ input: archive }
	);
}

function runExport(outputFile: string): void {
	// The image has no tar to copy a file out of a pod with, so the archive comes through stdout there
	if (kubernetesNamespace) {
		fs.writeFileSync(outputFile, runExportToStdout());
		return;
	}
	const containerId = runDockerComposeCommand([
		'run',
		'-d',
		containerName,
		'/app/pocket-id',
		'export',
		'--path',
		'/app/data/pocket-id-export.zip'
	]);

	try {
		// Wait until export finishes
		runDockerCommand(['wait', containerId]);
		runDockerCommand(['cp', `${containerId}:/app/data/pocket-id-export.zip`, outputFile]);
	} finally {
		runDockerCommand(['rm', '-f', containerId]);
	}

	expect(fs.existsSync(outputFile)).toBe(true);
}

function runExportToStdout(): Buffer {
	if (kubernetesNamespace) {
		return runKubectl([
			'exec',
			`deployment/${containerName}`,
			'--',
			'/app/pocket-id',
			'export',
			'--path',
			'-'
		]);
	}
	const res = runDockerComposeCommandRaw([
		'run',
		'--rm',
		'-T',
		containerName,
		'/app/pocket-id',
		'export',
		'--path',
		'-'
	]);
	return res;
}

function unzipExport(zipFile: string, destDir: string): void {
	fs.rmSync(destDir, { recursive: true, force: true });
	const zip = new AdmZip(zipFile);
	zip.extractAllTo(destDir, true);
}

function unzipExportBuffer(zipBuffer: Buffer, destDir: string): void {
	fs.rmSync(destDir, { recursive: true, force: true });
	const zip = new AdmZip(zipBuffer);
	zip.extractAllTo(destDir, true);
}

function hashFile(filePath: string): string {
	const buffer = fs.readFileSync(filePath);
	return crypto.createHash('sha256').update(buffer).digest('hex');
}

function getAllFiles(dir: string, root = dir): string[] {
	return fs.readdirSync(dir).flatMap((entry) => {
		// The actor host's data is not part of the example export and its contents differ between runs, so it is checked separately
		if (['.DS_Store', 'database.json', 'francis.bin'].includes(entry)) return [];

		const fullPath = path.join(dir, entry);
		const stat = fs.statSync(fullPath);
		return stat.isDirectory() ? getAllFiles(fullPath, root) : [path.relative(root, fullPath)];
	});
}

function hashAllFiles(dir: string): Record<string, string> {
	const files = getAllFiles(dir);
	const hashes: Record<string, string> = {};
	for (const relativePath of files) {
		const fullPath = path.join(dir, relativePath);
		hashes[relativePath] = hashFile(fullPath);
	}
	return hashes;
}

function runDockerCommand(args: string[], options?: ExecFileSyncOptions): string {
	return execFileSync('docker', args, {
		cwd: setupDir,
		stdio: 'pipe',
		maxBuffer: dockerCommandMaxBuffer,
		...options
	})
		.toString()
		.trim();
}

function runDockerComposeCommand(args: string[]): string {
	return runDockerComposeCommandRaw(args).toString().trim();
}

function runDockerComposeCommandRaw(args: string[], options?: ExecFileSyncOptions): Buffer {
	return execFileSync('docker', dockerComposeArgs(args), {
		cwd: setupDir,
		stdio: 'pipe',
		maxBuffer: dockerCommandMaxBuffer,
		...options
	}) as Buffer;
}

function dockerComposeArgs(args: string[]): string[] {
	let dockerComposeFile = 'docker-compose.yml';
	switch (mode) {
		case 'postgres':
			dockerComposeFile = 'docker-compose-postgres.yml';
			break;
		case 's3':
			dockerComposeFile = 'docker-compose-s3.yml';
			break;
		case 'francis':
			dockerComposeFile = 'docker-compose-francis.yml';
			break;
	}
	return ['compose', '-f', dockerComposeFile, ...args];
}
