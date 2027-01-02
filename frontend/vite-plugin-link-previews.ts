import fs from 'node:fs';
import type { Plugin } from 'vite-plus';

// The backend describes a link with the same words as the page it opens, see backend/frontend/link_preview.go
const keys = [
	'sign_in_to_appname',
	'auth_confirm_its_you_to_continue',
	'auth_login_code_from_link_description',
	'auth_accept_invite',
	'signup',
	'auth_create_your_account'
];

function readMessages(file: string): Record<string, string> {
	return JSON.parse(fs.readFileSync(`messages/${file}`, 'utf8'));
}

// Chat apps build link previews without running the app, so the backend needs these messages to put them into the page it serves
export function linkPreviews(): Plugin {
	return {
		name: 'pocket-id-link-previews',

		generateBundle() {
			// Only the client build is copied into the static site
			if (this.environment.name !== 'client') return;

			// A renamed message would otherwise only show up as an empty preview
			const english = readMessages('en.json');
			const missing = keys.filter((key) => !english[key]);
			if (missing.length) this.error(`Missing messages for link previews: ${missing.join(', ')}`);

			// Messages without a translation yet are in English, like in the UI
			const texts = Object.fromEntries(
				fs.globSync('*.json', { cwd: 'messages' }).map((file) => {
					const messages = readMessages(file);
					return [
						file.replace('.json', ''),
						Object.fromEntries(keys.map((key) => [key, messages[key] ?? english[key]]))
					];
				})
			);
			this.emitFile({
				type: 'asset',
				fileName: 'link-previews.json',
				source: JSON.stringify(texts)
			});
		}
	};
}
