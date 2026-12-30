import ApisService from '#lib/services/apis-service.ts';
import OidcService from '#lib/services/oidc-service.ts';
import type { OidcDiscoveryConfiguration } from '#lib/types/oidc.type.ts';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ fetch, params }) => {
	const apisService = new ApisService();
	const [api, clients, oidcConfiguration] = await Promise.all([
		apisService.get(params.id),
		apisService.listClients(params.id, { pagination: { page: 1, limit: 100 } }),
		fetch('/.well-known/openid-configuration').then(
			(response) => response.json() as Promise<OidcDiscoveryConfiguration>
		)
	]);
	const apiClient = api.clientId ? await new OidcService().getClient(api.clientId) : undefined;
	// Discovery lists the default key's algorithm first
	return {
		api,
		apiClient,
		clients: clients.data,
		defaultSigningAlgorithm: oidcConfiguration.id_token_signing_alg_values_supported[0]
	};
};
