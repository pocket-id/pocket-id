import type { ListRequestOptions, Paginated } from '#lib/types/list-request.type.ts';
import type { ClientMetaData } from '#lib/types/oidc.type.ts';
import { encodeClientIdParam } from '#lib/utils/client-id-util.ts';
import type {
	CustomScope,
	CustomScopeInput,
	ClaimMappingDto,
	ClaimMappingPolicy,
	ClaimMappingPolicyInput,
	ClaimMappingPolicyMetadataDto,
	ClaimMappingsPreview
} from '#lib/types/claim-mapping-policy.type.ts';
import APIService from './api-service';
import { pathSegment } from '#lib/utils/path-segment-util.ts';

class ClaimMappingPolicyService extends APIService {
	listClaimMappingPolicies = async (options?: ListRequestOptions, signal?: AbortSignal) => {
		const res = await this.api.get('/admin/claim-mapping-policies', {
			params: options,
			signal
		});
		return res.data as Paginated<ClaimMappingPolicyMetadataDto>;
	};

	getClaimMappingPolicy = async (id: string) => {
		const res = await this.api.get(`/admin/claim-mapping-policies/${pathSegment(id)}`);
		return res.data as ClaimMappingPolicy;
	};

	createClaimMappingPolicy = async (policy: ClaimMappingPolicyInput) => {
		const res = await this.api.post('/admin/claim-mapping-policies', policy);
		return res.data as ClaimMappingPolicyInput & { id: string };
	};

	updateClaimMappingPolicy = async (id: string, policy: Partial<ClaimMappingPolicyInput>) => {
		const res = await this.api.patch(`/admin/claim-mapping-policies/${pathSegment(id)}`, policy);
		return res.data as ClaimMappingPolicyInput & { id: string };
	};

	deleteClaimMappingPolicy = async (id: string) => {
		await this.api.delete(`/admin/claim-mapping-policies/${pathSegment(id)}`);
	};

	previewClaimMappings = async (
		userId: string,
		scopes: string[],
		claimMappings: ClaimMappingDto[],
		signal?: AbortSignal
	) => {
		const res = await this.api.post(
			'/admin/claim-mapping-policies/preview',
			{ userId, scopes, claimMappings },
			{ signal }
		);
		return res.data as ClaimMappingsPreview;
	};

	listClients = async (id: string, options?: ListRequestOptions) => {
		const res = await this.api.get(`/admin/claim-mapping-policies/${pathSegment(id)}/clients`, {
			params: options
		});
		return res.data as Paginated<ClientMetaData>;
	};

	listAssignableClients = async (
		id: string,
		options?: ListRequestOptions,
		signal?: AbortSignal
	) => {
		const res = await this.api.get(
			`/admin/claim-mapping-policies/${pathSegment(id)}/assignable-clients`,
			{ params: options, signal }
		);
		return res.data as Paginated<ClientMetaData>;
	};

	assignClient = async (id: string, clientId: string) => {
		await this.api.post(
			`/admin/claim-mapping-policies/${pathSegment(id)}/clients/${encodeClientIdParam(clientId)}`
		);
	};

	removeClient = async (id: string, clientId: string) => {
		await this.api.delete(
			`/admin/claim-mapping-policies/${pathSegment(id)}/clients/${encodeClientIdParam(clientId)}`
		);
	};

	listCustomScopes = async (options?: ListRequestOptions, signal?: AbortSignal) => {
		const res = await this.api.get('/admin/custom-scopes', { params: options, signal });
		return res.data as Paginated<CustomScope>;
	};

	listCustomScopeKeys = async () => {
		const res = await this.api.get('/admin/custom-scopes/keys');
		return res.data as string[];
	};

	createCustomScope = async (scope: CustomScopeInput) => {
		const res = await this.api.post('/admin/custom-scopes', scope);
		return res.data as CustomScope;
	};

	updateCustomScope = async (id: string, scope: CustomScopeInput) => {
		const res = await this.api.put(`/admin/custom-scopes/${pathSegment(id)}`, scope);
		return res.data as CustomScope;
	};

	deleteCustomScope = async (id: string) => {
		await this.api.delete(`/admin/custom-scopes/${pathSegment(id)}`);
	};
}

export default ClaimMappingPolicyService;
