export type ScimServiceProvider = {
	id: string;
	endpoint: string;
	hasToken: boolean;
	skipCertVerify: boolean;
	skipGroups: boolean;
	disabled: boolean;
	lastSyncedAt?: string;
	createdAt: string;
};

export type ScimServiceProviderCreate = {
	endpoint: string;
	token?: string;
	skipCertVerify: boolean;
	skipGroups: boolean;
	disabled: boolean;
	clientId: string;
};
