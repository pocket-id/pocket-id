import type { Adapter } from '@sveltejs/kit';
import fs from 'node:fs';
import path from 'node:path';

// Drops the uncompressed copy of every file that has a gzip one, because the backend embeds the output and can unpack that for the rare client without compression
// The backend fills the nonce into index.html and the release build moves the SBOM out of the output, so these files stay
export function compressedOnly(adapter: Adapter, outputPath: string): Adapter {
	return {
		...adapter,
		async adapt(builder) {
			await adapter.adapt(builder);
			for (const file of fs.readdirSync(outputPath, { recursive: true, encoding: 'utf8' })) {
				if (!file.endsWith('.gz') || file === 'index.html.gz' || file.startsWith('cyclonedx'))
					continue;
				fs.rmSync(path.join(outputPath, file.slice(0, -'.gz'.length)));
			}
		}
	};
}
