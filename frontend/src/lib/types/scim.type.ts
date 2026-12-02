export type ScimServiceProvider = {
	id: string;
	endpoint: string;
	hasToken: boolean;
	skipCertVerify: boolean;
	lastSyncedAt?: string;
	createdAt: string;
};

export type ScimServiceProviderCreate = {
	endpoint: string;
	token?: string;
	skipCertVerify: boolean;
	oidcClientId: string;
};
