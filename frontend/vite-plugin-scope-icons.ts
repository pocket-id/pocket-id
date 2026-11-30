import { icons, metadata } from '@iconify-json/solar';
import type { Plugin } from 'vite-plus';

// Admins can give a scope any Solar duotone icon, so each one is a file the browser loads only when a page shows it
const suffix = '-bold-duotone';
const urlPrefix = '/scope-icons/';
const namesModuleId = 'virtual:scope-icon-names';

function iconSvg(name: string) {
	const icon = icons.icons[name + suffix];
	const width = icon.width ?? icons.width ?? 24;
	const height = icon.height ?? icons.height ?? 24;
	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${width} ${height}">${icon.body}</svg>`;
}

export function scopeIcons(): Plugin {
	const names = Object.keys(icons.icons)
		.filter((key) => key.endsWith(suffix))
		.map((key) => key.slice(0, -suffix.length))
		.sort();

	// The picker searches the category too, so "Messages" finds the letter icons
	const categoryByName = new Map<string, string>();
	for (const [category, members] of Object.entries(metadata.categories ?? {})) {
		for (const member of members) {
			if (member.endsWith(suffix)) categoryByName.set(member.slice(0, -suffix.length), category);
		}
	}

	return {
		name: 'pocket-id-scope-icons',

		resolveId(id) {
			return id === namesModuleId ? '\0' + namesModuleId : undefined;
		},

		load(id) {
			if (id !== '\0' + namesModuleId) return;
			const entries = names.map((name) => [name, categoryByName.get(name) ?? '']);
			return `export default ${JSON.stringify(entries)};`;
		},

		// The dev server answers from memory instead of writing the files
		configureServer(server) {
			server.middlewares.use(urlPrefix, (req, res, next) => {
				const name = req.url?.match(/^\/([a-z0-9-]+)\.svg$/)?.[1];
				if (!name || !names.includes(name)) return next();
				res.setHeader('Content-Type', 'image/svg+xml');
				res.end(iconSvg(name));
			});
		},

		generateBundle() {
			// Only the client build is copied into the static site
			if (this.environment.name !== 'client') return;
			for (const name of names) {
				this.emitFile({
					type: 'asset',
					fileName: `${urlPrefix.slice(1)}${name}.svg`,
					source: iconSvg(name)
				});
			}
		}
	};
}
