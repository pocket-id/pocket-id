import type { AppConfig } from '#lib/types/application-configuration.type.ts';
import type { User } from '#lib/types/user.type.ts';
import { isEmailVerificationPending } from './email-verification-util.ts';

// Returns the path to redirect to based on the current path and user authentication status
// If no redirect is needed, it returns null
// The hash is passed separately because load functions can't read it from the URL
export function getAuthRedirectPath(
	url: URL,
	hash: string,
	user: User | null,
	appConfig: AppConfig | null
) {
	const path = url.pathname;
	const isSignedIn = !!user;
	const isAdmin = user?.isAdmin;

	const isUnauthenticatedOnlyPath =
		path == '/login' ||
		(path.startsWith('/login/') && path != '/login/alternative/code') ||
		path == '/lc' ||
		path == '/signup' ||
		path == '/signup/setup' ||
		path.startsWith('/st/');

	const isPublicPath =
		path.startsWith('/lc/') ||
		[
			'/interaction',
			'/interaction/error',
			'/end-session',
			'/logout',
			'/login/alternative/code',
			'/device',
			'/release-email',
			'/health',
			'/healthz'
		].includes(path);

	const isAdminPath = path == '/settings/admin' || path.startsWith('/settings/admin/');
	const isSettingsPath = path == '/settings' || path.startsWith('/settings/');

	if (!isUnauthenticatedOnlyPath && !isPublicPath && !isSignedIn) {
		const redirect = url.pathname + url.search + hash;
		return `/login?redirect=${encodeURIComponent(redirect)}`;
	}

	if (isUnauthenticatedOnlyPath && isSignedIn) {
		return '/settings';
	}

	if (isAdminPath && !isAdmin) {
		return '/settings';
	}

	// A user who still has to verify their email can only reach their account settings until they do
	if (
		isSettingsPath &&
		path != '/settings/account' &&
		isEmailVerificationPending(user, appConfig)
	) {
		return '/settings/account';
	}

	return null;
}
