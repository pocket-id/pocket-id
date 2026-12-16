import type { Appearance } from '#lib/components/appearance/appearance.svelte.ts';
import type { CustomClaim } from './custom-claim.type';
import type { Feature } from './feature.type';
import type { UserField } from './user-field.type';

export type AppConfig = {
	appName: string;
	homePageUrl: string;
	allowOwnAccountEdit: boolean;
	allowUserSignups: 'disabled' | 'withToken' | 'open';
	emailLoginCodes: 'disabled' | 'enabled' | 'optIn';
	emailLoginCodesForAdmins: boolean;
	deviceLoginEnabled: boolean;
	emailVerification: 'disabled' | 'optional' | 'required';
	ldapEnabled: boolean;
	ldapAllowProfilePictureOverride: boolean;
	uiConfigDisabled: boolean;
	appearance: Partial<Appearance>;
	requireUserEmail: boolean;
	tracingEnabled: boolean;
	iconLibrary: 'default' | 'custom' | 'disabled';
	smtpEnabled: boolean;
	userFields: UserField[];
};

export type AllAppConfig = AppConfig & {
	preferGroupCustomClaims: boolean;
	// The names of the asset files set in the environment, keyed by their variable
	assetEnvFiles: Record<string, string>;
	// General
	sessionDuration: number;
	emailsVerified: boolean;
	signupDefaultUserGroupIDs: string[];
	signupDefaultCustomClaims: CustomClaim[];
	// Email
	smtpHost: string;
	smtpPort: string;
	smtpFrom: string;
	smtpUser: string;
	smtpPassword: string;
	smtpTls: 'none' | 'starttls' | 'tls';
	smtpSkipCertVerify: boolean;
	// LDAP
	ldapUrl: string;
	ldapBindDn: string;
	ldapBindPassword: string;
	ldapBase: string;
	ldapUserSearchFilter: string;
	ldapUserGroupSearchFilter: string;
	ldapSkipCertVerify: boolean;
	ldapAttributeUserUniqueIdentifier: string;
	ldapAttributeUserUsername: string;
	ldapAttributeUserEmail: string;
	ldapAttributeUserFirstName: string;
	ldapAttributeUserLastName: string;
	ldapAttributeUserDisplayName: string;
	ldapAttributeUserProfilePicture: string;
	ldapAttributeUserLanguage: string;
	ldapAttributeGroupMember: string;
	ldapAttributeGroupUniqueIdentifier: string;
	ldapAttributeGroupName: string;
	ldapAdminGroupName: string;
	ldapSoftDeleteUsers: boolean;
	// WebAuthn
	webauthnUserVerification: 'required' | 'preferred';
	webauthnAllowSyncedPasskeys: boolean;
	webauthnAuthenticatorAttachment: 'any' | 'platform' | 'cross-platform';
	webauthnAttestation: 'none' | 'verified' | 'l1' | 'l2' | 'l3';
	// OIDC
	cimdUrlAllowlist: string[];
	autoCreateClientSecret: boolean;
	// Features
	enabledFeatures: Feature[];
};

export type AppConfigRawResponse = {
	key: string;
	type: string;
	value: string;
	envOverride?: boolean;
}[];

export type AppVersionInformation = {
	isUpToDate: boolean | null;
	newestVersion: string | null;
	currentVersion: string;
};
