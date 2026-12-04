import AppConfigService from '#lib/services/app-config-service.ts';
import UserService from '#lib/services/user-service.ts';
import { m } from '#lib/paraglide/messages.js';
import { getLocale } from '#lib/paraglide/runtime.js';
import appConfigStore from '#lib/stores/application-configuration-store.ts';
import userStore from '#lib/stores/user-store.ts';
import {
	getAxiosErrorCode,
	getAxiosErrorMessage,
	getAxiosErrorRequestId
} from '#lib/utils/error-util.ts';
import { setLocaleForLibraries } from '#lib/utils/locale.util.ts';
import { getAuthRedirectPath } from '#lib/utils/redirection-util.ts';
import { setTracingEnabled } from '#lib/utils/tracing-util.ts';
import { redirect } from '@sveltejs/kit';
import type { LayoutLoad } from './$types';

export const ssr = false;

export const load: LayoutLoad = async ({ url }) => {
	// SvelteKit hides the hash from load functions, but on a full page load, such as a link from an email, the browser still shows the address being loaded
	// Signing in keeps the hash this way, so a link to a tab like #preferences opens that tab afterwards
	const hash =
		location.pathname + location.search === url.pathname + url.search ? location.hash : '';

	const userService = new UserService();
	const appConfigService = new AppConfigService();

	const userPromise = userService.getCurrent().catch((e) => {
		// A session can also end without signing out, such as after being idle or when the browser closes
		if (getAxiosErrorCode(e) === 'not_signed_in') userStore.clearUser();
		return null;
	});

	const appConfigPromise = appConfigService.list().catch((e) => {
		const fallbackMessage = e instanceof Error ? e.message : m.an_unknown_error_occurred();
		console.error(
			`Failed to get application configuration: ${getAxiosErrorMessage(e, fallbackMessage)}`,
			{
				requestId: getAxiosErrorRequestId(e)
			}
		);
		return null;
	});

	const [user, appConfig] = await Promise.all([userPromise, appConfigPromise]);

	const redirectPath = getAuthRedirectPath(url, hash, user, appConfig);
	if (redirectPath) {
		redirect(302, redirectPath);
	}

	if (user) {
		// Save the language the UI shows for a user who never picked one, so the emails they get use it too
		// A failure is harmless, as the next visit tries again
		if (!user.locale) {
			user.locale = getLocale();
			userService.updateCurrent({ locale: user.locale }).catch((e) => {
				console.warn('Failed to save the language of the user:', e);
			});
		}
		await userStore.setUser(user);
	}

	if (appConfig) {
		appConfigStore.set(appConfig);
	}

	// Only export traces when the backend is configured to forward them; otherwise the SPA would POST spans to an unregistered endpoint.
	// When enabled this dynamically imports the OpenTelemetry libraries, so awaiting it ensures the tracer provider is ready before any traced navigation or request.
	await setTracingEnabled(appConfig?.tracingEnabled ?? false);

	await setLocaleForLibraries();

	return {
		user,
		appConfig
	};
};
