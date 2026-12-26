import type { AppConfig } from '#lib/types/application-configuration.type.ts';
import type { User, UserPreferences } from '#lib/types/user.type.ts';

// Admins can't get login codes by email while they are left out, since no user setting could turn codes on for them
export function loginCodesOffered(user: Pick<User, 'isAdmin'>, appConfig: AppConfig) {
	return (
		appConfig.emailLoginCodes !== 'disabled' &&
		(!user.isAdmin || appConfig.emailLoginCodesForAdmins)
	);
}

// Mirrors the backend rule for whether a requested login code reaches the user, which gives them a way back in without a passkey
// A user who never chose gets the admin's default
export function getsLoginCodes(
	user: User | null | undefined,
	preferences: UserPreferences,
	appConfig: AppConfig | null | undefined
) {
	return (
		!!user?.email &&
		!user.emailUnconfirmed &&
		!!appConfig &&
		loginCodesOffered(user, appConfig) &&
		(preferences.emailLoginCodes ?? appConfig.emailLoginCodes !== 'optIn')
	);
}
