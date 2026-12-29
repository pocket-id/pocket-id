import { m } from '#lib/paraglide/messages.js';
import AppConfigService from '#lib/services/app-config-service.ts';
import FeatureService from '#lib/services/feature-service.ts';
import WebAuthnService from '#lib/services/webauthn-service.ts';
import type { OidcDiscoveryConfiguration } from '#lib/types/oidc.type.ts';
import { error } from '@sveltejs/kit';
import { categories, type Category } from '../categories.ts';
import type { PageLoad } from './$types';

// Every tab loads the configuration and the features again, so a tab never starts from values another tab has saved since, and a feature that is in use by now can't be turned off
export const load: PageLoad = async ({ params, fetch, depends }) => {
	depends('app:features');

	const category = params.category as Category;
	if (!categories.includes(category)) error(404, m.page_not_found());

	const [{ appConfig, envOverrides }, features, oidcConfiguration, migration] = await Promise.all([
		new AppConfigService().listWithEnvOverrides(),
		new FeatureService().list(),
		category === 'oidc'
			? fetch('/.well-known/openid-configuration').then(
					(res) => res.json() as Promise<OidcDiscoveryConfiguration>
				)
			: undefined,
		category === 'general' ? new WebAuthnService().getMigration() : undefined
	]);

	return { category, appConfig, envOverrides, features, oidcConfiguration, migration };
};
