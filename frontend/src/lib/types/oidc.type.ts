import type { Jwk } from '#lib/utils/jwk-util.ts';
import type { UserGroup, UserGroupMinimal } from './user-group.type';

export type ClientType = 'standard' | 'cimd';

export type ClientMetaData = {
	id: string;
	name: string;
	hasLogo: boolean;
	hasDarkLogo: boolean;
	requiresReauthentication: boolean;
	launchURL?: string;
	clientType: ClientType;
};

export type ClientFederatedIdentity = {
	issuer: string;
	subject?: string;
	audience?: string;
	jwks?: string | undefined;
	publicKeys?: Jwk[];
	replayProtection: boolean;
};

export type ClientSecret = {
	id: string;
	// The first characters of the secret, empty for secrets created before Pocket ID supported multiple secrets
	prefix: string;
	createdAt: string;
	expiresAt: string | null;
	isActive: boolean;
};

// The clear-text value of a secret is only returned when it is created and cannot be retrieved afterwards
export type ClientSecretCreated = ClientSecret & {
	secret: string;
};

export type ClientCredentials = {
	federatedIdentities: ClientFederatedIdentity[];
	secrets: ClientSecret[];
};

export type OidcDiscoveryConfiguration = {
	issuer: string;
	authorization_endpoint: string;
	token_endpoint: string;
	userinfo_endpoint: string;
	end_session_endpoint: string;
	jwks_uri: string;
	id_token_signing_alg_values_supported: string[];
};

export type Client = ClientMetaData & {
	notes: string;
	callbackURLs: string[];
	logoutCallbackURLs: string[];
	backchannelLogoutURL: string;
	isPublic: boolean;
	pkceEnabled: boolean;
	requiresReauthentication: boolean;
	requiresPushedAuthorizationRequests: boolean;
	skipConsent: boolean;
	deviceCodeEnabled: boolean;
	idTokenSignedResponseAlg?: string;
	credentials?: ClientCredentials;
	launchURL?: string;
	isGroupRestricted: boolean;
	pkceSupported: boolean;
	accessTokenDurationMinutes: number;
	refreshTokenDurationMinutes: number;
	claimMappingPolicyId?: string;
	disabled: boolean;
};

export type ClientCreated = Client & {
	createdSecret?: ClientSecretCreated;
};

export type ClientTokenLifetimes = Pick<
	Client,
	'accessTokenDurationMinutes' | 'refreshTokenDurationMinutes'
>;

export type ClientWithAllowedUserGroups = Client & {
	allowedUserGroups: UserGroup[];
};

export type ClientWithAllowedGroups = Client & {
	allowedUserGroups: UserGroupMinimal[];
};

export type ClientUpdate = Omit<
	Client,
	'id' | 'logoURL' | 'hasLogo' | 'hasDarkLogo' | 'pkceSupported' | 'clientType' | 'credentials'
> & {
	// Secrets are managed through their own endpoints, so requests only carry the federated identities
	credentials?: Pick<ClientCredentials, 'federatedIdentities'>;
};
export type ClientCreate = ClientUpdate & {
	id?: string;
};
export type ClientUpdateWithLogo = ClientUpdate & {
	logo: File | null | undefined;
	darkLogo: File | null | undefined;
};

export type ClientCreateWithLogo = ClientCreate & {
	logo?: File | null;
	logoUrl?: string;
	darkLogo?: File | null;
	darkLogoUrl?: string;
};

export type ClientLogoPreset = {
	name: string;
	reference: string;
	logoUrl: string;
	darkLogoUrl: string | null;
};

export type EndSessionParams = {
	idTokenHint: string;
	clientId: string;
	postLogoutRedirectUri: string;
	state: string;
};

export type OidcDeviceCodeInfo = {
	scope: string[];
	scopeInfo: InteractionScopeInfo[];
	api?: RequestedApi;
	reauthenticationRequired: boolean;
	client: ClientMetaData;
};

export type AccessibleClient = ClientMetaData & {
	lastUsedAt: Date | null;
};

export type AuthorizedClient = {
	scope: string;
	client: ClientMetaData;
	lastUsedAt: Date;
};

export type InteractionStep = 'authenticate' | 'select_account' | 'reauthenticate' | 'consent';

export type InteractionScopeInfo = {
	key: string;
	name: string;
	description?: string;
	icon?: string;
	builtIn: boolean;
};

// The API a client asks access to
export type RequestedApi = {
	name: string;
	audience: string;
};

export type InteractionClient = Pick<
	ClientMetaData,
	'id' | 'name' | 'hasLogo' | 'hasDarkLogo' | 'clientType'
>;

export type InteractionSession = {
	id: string;
	scopes: string[];
	scopeInfo: InteractionScopeInfo[];
	api?: RequestedApi;
	client: InteractionClient;
	currentStep?: InteractionStep;
	requiredSteps: InteractionStep[];
};

export type CompleteInteractionResponse = {
	interaction?: InteractionSession;
	redirectUrl?: string;
};
