// The API that represents Pocket ID itself, which the backend keeps in sync and admins can only grant clients access to
export const builtInApiId = '00000000-0000-0000-0000-000000000000';

type ApiPermission = {
	id: string;
	key: string;
	name: string;
	description?: string;
	icon: string;
	allowedForCimdClients: boolean;
};

export type Api = {
	id: string;
	name: string;
	resource: string;
	createdAt: string;
	permissions: ApiPermission[];
	allowCimdClients: boolean;
	// Empty while the default key signs the API's access tokens
	accessTokenSigningAlg: string;
	// The client the API itself signs in with, which may exchange the tokens the API receives
	clientId: string | null;
};

export type ApiCreate = {
	name: string;
	resource: string;
};

export type ApiUpdate = {
	name: string;
	resource: string;
	accessTokenSigningAlg: string;
	clientId: string | null;
};

export type ApiPermissionInput = {
	key: string;
	name: string;
	description: string;
	icon: string;
};

export type ApiClientGrant = {
	userDelegatedAccess: boolean;
	clientAccess: boolean;
	userDelegatedPermissionIds: string[];
	clientPermissionIds: string[];
};

export type ApiCimdAccessUpdate = {
	enabled: boolean;
	permissionIds: string[];
};

export type ApiClient = {
	id: string;
	name: string;
	clientType: string;
	isPublic: boolean;
	hasLogo: boolean;
	hasDarkLogo: boolean;
};

export type ApiClientAccess = ApiClientGrant & {
	client: ApiClient;
	cimdGrantedAccess: boolean;
	cimdGrantedPermissionIds: string[];
};

export type ClientApiGrant = ApiClientGrant & {
	api: Api;
	cimdGrantedAccess: boolean;
	cimdGrantedPermissionIds: string[];
};
