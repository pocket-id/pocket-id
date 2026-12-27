import FeatureService from '#lib/services/feature-service.ts';
import VersionService from '#lib/services/version-service.ts';
import WarningService from '#lib/services/warning-service.ts';
import WebAuthnService from '#lib/services/webauthn-service.ts';
import type { AppVersionInformation } from '#lib/types/application-configuration.type.ts';
import { redirect } from '@sveltejs/kit';
import type { LayoutLoad } from './$types';

export const load: LayoutLoad = async ({ depends, parent, untrack }) => {
	depends('app:features');

	const versionService = new VersionService();
	const webauthnService = new WebAuthnService();

	// The root layout loads the session again on every navigation, and tracking it would repeat all of this on each click in the settings
	const { user } = await untrack(parent);

	const [currentVersion, newestVersion, warnings, passkeys, features] = await Promise.all([
		versionService.getCurrentVersion(),
		// Only admins see updates and may read the warnings, and a failed check shows none
		user?.isAdmin ? versionService.getNewestVersion().catch(() => null) : null,
		user?.isAdmin ? new WarningService().list().catch(() => []) : [],
		webauthnService.listCredentials(),
		new FeatureService().list()
	]);

	// If newestVersion is empty, it means the check is disabled or failed.
	// In this case, we assume the version is up to date.
	// Only release builds (e.g. "2.19.1") can need an update, since next builds (e.g. "v2.19.1-next") are built ahead of the latest release and other builds carry their commit.
	// The latest version is cached on the server, so right after an upgrade it can still name an older release, which must not count as an update
	const isUpToDate =
		!newestVersion ||
		!/^\d+\.\d+\.\d+$/.test(currentVersion) ||
		newestVersion.localeCompare(currentVersion, undefined, { numeric: true }) <= 0;

	const versionInformation: AppVersionInformation = {
		currentVersion,
		newestVersion,
		isUpToDate
	};

	const skipPasskeySetup =
		parseInt(localStorage.getItem('skip-passkey-setup-until') ?? '0') > Date.now();

	if (!skipPasskeySetup && passkeys.length === 0) {
		redirect(303, '/signup/add-passkey');
	}

	return {
		versionInformation,
		warnings,
		features
	};
};
