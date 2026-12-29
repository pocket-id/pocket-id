export type Passkey = {
	id: string;
	name: string;
	createdAt: string;
	aaguid: string;
	hasIcon: boolean;
	attestationVerified: boolean;
	verifiedAuthenticatorName?: string;
	outdated: boolean;
	replaced: boolean;
};

export type PasskeyMigration = {
	previousDomain?: string;
	appsUpdated: boolean;
	usersAffected: number;
	usersRemaining: number;
	usersRemindable: number;
	remindedAt?: string;
	outdatedPasskeys: number;
};
