import { paraglideVitePlugin } from '@inlang/paraglide-js';
import { sveltekit } from '@sveltejs/kit/vite';
import adapter from '@sveltejs/adapter-static';
import { vitePreprocess } from '@sveltejs/vite-plugin-svelte';
import tailwindcss from '@tailwindcss/vite';
import sbom from 'rollup-plugin-sbom';
import Icons from 'unplugin-icons/vite';
import { defineConfig, type Plugin, lazyPlugins } from 'vite-plus';
import { compressedOnly } from './compressed-only-adapter';
import { linkPreviews } from './vite-plugin-link-previews';
import { scopeIcons } from './vite-plugin-scope-icons';

const outputPath = process.env.BUILD_OUTPUT_PATH ?? '../backend/frontend/dist';

export default defineConfig(() => {
	const frontendSbom = sbom({
		includeWellKnown: false,
		outDir: 'cyclonedx',
		outFilename: 'frontend.cdx',
		saveTimestamp: false
	}) as Plugin;
	frontendSbom.applyToEnvironment = (environment) => environment.name === 'client';

	return {
		cacheDir: process.env.VITE_CACHE_DIR,
		plugins: lazyPlugins(() => [
			sveltekit({
				preprocess: vitePreprocess(),
				compilerOptions: {
					warningFilter: (warning) => warning.code !== 'state_referenced_locally'
				},
				adapter: compressedOnly(
					adapter({
						fallback: 'index.html',
						pages: outputPath,
						precompress: true
					}),
					outputPath
				)
			}),
			tailwindcss(),
			Icons({ compiler: 'svelte' }),
			scopeIcons(),
			linkPreviews(),
			frontendSbom,
			paraglideVitePlugin({
				project: './project.inlang',
				outdir: './src/lib/paraglide',
				emitTsDeclarations: true,
				cookieName: 'locale',
				strategy: ['cookie', 'preferredLanguage', 'baseLocale']
			})
		]),

		server: {
			host: process.env.HOST,
			// SvelteKit replaces Vite's default allow list, which would include the workspace, so the linked UI package needs its own entry
			fs: { allow: ['../packages/ui'] },
			proxy: {
				'/api': {
					target: process.env.DEVELOPMENT_BACKEND_URL || 'http://localhost:1411'
				},
				'/internal': {
					target: process.env.DEVELOPMENT_BACKEND_URL || 'http://localhost:1411'
				},
				'/.well-known': {
					target: process.env.DEVELOPMENT_BACKEND_URL || 'http://localhost:1411'
				},
				'/app.webmanifest': {
					target: process.env.DEVELOPMENT_BACKEND_URL || 'http://localhost:1411'
				},
				'^/authorize(?:\\?.*)?$': {
					target: process.env.DEVELOPMENT_BACKEND_URL || 'http://localhost:1411'
				}
			}
		}
	};
});
