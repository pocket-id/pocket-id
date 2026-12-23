import type { Locale } from '#lib/paraglide/runtime.js';
import type { CustomClaim } from './custom-claim.type';
import type { UserGroupMinimal } from './user-group.type';

export type User = {
	id: string;
	username: string;
	email: string | undefined;
	emailVerified: boolean;
	firstName: string;
	lastName?: string;
	displayName: string;
	isAdmin: boolean;
	userGroups: UserGroupMinimal[];
	customClaims: CustomClaim[];
	locale?: Locale;
	ldapId?: string;
	disabled?: boolean;
	emailVerificationDeadline?: string;
	// The user entered the email themselves without confirming it, so it gets no login codes
	emailUnconfirmed: boolean;
};

export type UserPreferences = {
	signInNotifications: 'disabled' | 'always' | 'unrecognizedBrowser';
	apiKeyExpiryEmails: boolean;
	// null until the user chooses, which leaves it to the admin's default
	emailLoginCodes: boolean | null;
	pinnedApps: string[];
	backupPasskeyReminderDismissedAt: string | null;
};

export type EmailChange = {
	email: string;
	expiresAt: string;
};

export type UserCreate = Omit<
	User,
	'id' | 'customClaims' | 'ldapId' | 'userGroups' | 'emailVerificationDeadline' | 'emailUnconfirmed'
>;

export type AccountUpdate = Omit<UserCreate, 'isAdmin' | 'disabled' | 'emailVerified'>;

export type UserSignUp = Omit<
	UserCreate,
	'isAdmin' | 'disabled' | 'displayName' | 'emailVerified'
> & {
	token?: string;
};
