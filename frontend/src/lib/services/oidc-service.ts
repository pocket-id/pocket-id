import type { ListRequestOptions, Paginated } from '#lib/types/list-request.type.ts';
import type {
	AccessibleClient,
	AuthorizedClient,
	CompleteInteractionResponse,
	EndSessionParams,
	InteractionSession,
	InteractionStep,
	Client,
	ClientCreate,
	ClientCreated,
	ClientLogoPreset,
	ClientSecret,
	ClientSecretCreated,
	ClientUpdate,
	ClientWithAllowedGroups,
	ClientWithAllowedUserGroups,
	OidcDeviceCodeInfo
} from '#lib/types/oidc.type.ts';
import type { ScimServiceProvider } from '#lib/types/scim.type.ts';
import { cachedClientLogo } from '#lib/utils/cached-asset-util.ts';
import { encodeClientIdParam } from '#lib/utils/client-id-util.ts';
import APIService from './api-service';
import { pathSegment } from '#lib/utils/path-segment-util.ts';

class OidcService extends APIService {
	getAuthorizeInteraction = async (id: string) => {
		const { data } = await this.api.get<InteractionSession>(
			`/oidc/interactions/${pathSegment(id)}`
		);
		return data;
	};

	getEndSessionRequest = async (params: EndSessionParams) => {
		const { data } = await this.api.get<{ clientName: string }>('/oidc/end-session/request', {
			params: {
				id_token_hint: params.idTokenHint,
				client_id: params.clientId,
				post_logout_redirect_uri: params.postLogoutRedirectUri
			}
		});
		return data;
	};

	// Returns the app's post-logout URL, which is empty when the app registered none
	confirmEndSession = async (params: EndSessionParams) => {
		const { data } = await this.api.post<{ redirectUrl: string }>(
			'/oidc/end-session/confirm',
			params
		);
		return data.redirectUrl;
	};

	completeAuthorizeInteractionStep = async (
		id: string,
		step: InteractionStep,
		scopes?: string[]
	) => {
		const { data } = await this.api.post<CompleteInteractionResponse>(
			`/oidc/interactions/${pathSegment(id)}/complete`,
			{ step, scopes }
		);
		return data;
	};

	listClients = async (options?: ListRequestOptions, signal?: AbortSignal) => {
		const res = await this.api.get('/admin/clients', { params: options, signal });
		return res.data as Paginated<ClientWithAllowedGroups>;
	};

	createClient = async (client: ClientCreate) =>
		(await this.api.post('/admin/clients', client)).data as ClientCreated;

	removeClient = async (id: string) => {
		await this.api.delete(`/admin/clients/${encodeClientIdParam(id)}`);
	};

	getClient = async (id: string) =>
		(await this.api.get(`/admin/clients/${encodeClientIdParam(id)}`))
			.data as ClientWithAllowedUserGroups;

	updateClient = async (id: string, client: Partial<ClientUpdate>) =>
		(await this.api.patch(`/admin/clients/${encodeClientIdParam(id)}`, client)).data as Client;

	refreshClient = async (id: string) =>
		(await this.api.post(`/admin/clients/${encodeClientIdParam(id)}/refresh`))
			.data as ClientWithAllowedUserGroups;

	updateClientLogo = async (client: Client, image: File | null, light: boolean = true) => {
		const hasLogo = light ? client.hasLogo : client.hasDarkLogo;

		if (hasLogo && !image) {
			await this.removeClientLogo(client.id, light);
			return;
		}
		if (!hasLogo && !image) {
			return;
		}

		const formData = new FormData();
		formData.append('file', image!);

		await this.api.post(`/admin/clients/${encodeClientIdParam(client.id)}/logo`, formData, {
			params: { light }
		});
		cachedClientLogo.bustCache(client.id);
	};

	removeClientLogo = async (id: string, light: boolean = true) => {
		await this.api.delete(`/admin/clients/${encodeClientIdParam(id)}/logo`, {
			params: { light }
		});
		cachedClientLogo.bustCache(id);
	};

	searchLogoPresets = async (search: string, signal?: AbortSignal) => {
		const { data } = await this.api.get<ClientLogoPreset[]>('/admin/logo-presets', {
			params: { search },
			signal
		});
		return data;
	};

	listClientSecrets = async (id: string) =>
		(await this.api.get(`/admin/clients/${encodeClientIdParam(id)}/secrets`))
			.data as ClientSecret[];

	createClientSecret = async (id: string, expiresAt: Date | null) =>
		(
			await this.api.post(`/admin/clients/${encodeClientIdParam(id)}/secrets`, {
				expiresAt: expiresAt?.toISOString() ?? null
			})
		).data as ClientSecretCreated;

	deleteClientSecret = async (id: string, secretId: string) => {
		await this.api.delete(
			`/admin/clients/${encodeClientIdParam(id)}/secrets/${pathSegment(secretId)}`
		);
	};

	updateAllowedUserGroups = async (id: string, userGroupIds: string[]) => {
		const res = await this.api.put(
			`/admin/clients/${encodeClientIdParam(id)}/allowed-user-groups`,
			{
				userGroupIds
			}
		);
		return res.data as ClientWithAllowedUserGroups;
	};

	verifyDeviceCode = async (userCode: string, scopes: string[]) => {
		return await this.api.post('/oidc/device/verify', { scopes }, { params: { code: userCode } });
	};

	getDeviceCodeInfo = async (userCode: string): Promise<OidcDeviceCodeInfo> => {
		const response = await this.api.get('/oidc/device/info', { params: { code: userCode } });
		return response.data;
	};

	getClientPreview = async (id: string, userId: string, scopes: string) => {
		const response = await this.api.get(
			`/admin/clients/${encodeClientIdParam(id)}/preview/${pathSegment(userId)}`,
			{
				params: { scopes }
			}
		);
		return response.data;
	};

	listOwnAccessibleClients = async (options?: ListRequestOptions, signal?: AbortSignal) => {
		const res = await this.api.get('/users/me/clients', { params: options, signal });
		return res.data as Paginated<AccessibleClient>;
	};

	listOwnAuthorizedClients = async (options?: ListRequestOptions, signal?: AbortSignal) => {
		const res = await this.api.get('/users/me/authorized-clients', {
			params: options,
			signal
		});
		return res.data as Paginated<AuthorizedClient>;
	};

	revokeOwnAuthorizedClient = async (clientId: string) => {
		await this.api.delete(`/users/me/authorized-clients/${encodeClientIdParam(clientId)}`);
	};

	getScimResourceProvider = async (clientId: string) => {
		const res = await this.api.get(
			`/admin/clients/${encodeClientIdParam(clientId)}/scim-service-provider`
		);
		return res.data as ScimServiceProvider;
	};
}

export default OidcService;
