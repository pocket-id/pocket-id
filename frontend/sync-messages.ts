import { createServer } from 'vite-plus';

// Starting a dev server compiles the messages exactly like the one a developer has open, unlike the Paraglide CLI, whose output breaks it
// The separate cache folder keeps that server's optimized dependencies untouched
const server = await createServer({
	cacheDir: 'node_modules/.vite-sync-messages',
	logLevel: 'error',
	server: { middlewareMode: true, ws: false }
});
await server.close();
